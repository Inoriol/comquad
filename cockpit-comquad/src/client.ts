// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

declare global {
    interface Window {
        cockpit: {
            spawn: (args: string[], options?: {
                directory?: string;
                err?: string;
                environ?: string[];
                superuser?: string | null;
            }) => Promise<string>;
        };
    }
    const cockpit: {
        spawn: (args: string[], options?: {
            directory?: string;
            err?: string;
            environ?: string[];
            superuser?: string | null;
        }) => Promise<string>;
    };
}

import type {
    Project,
    Container,
    ViewData,
    UnitFile,
    LifecycleData,
    DownData,
    UpData,
    LogsData,
    DryRunData,
    RunData
} from './types';

interface ComquadResponse<T> {
    version: string;
    data: T;
}

interface ComquadError {
    version: string;
    error: {
        code: string;
        message: string;
    };
}

function parseResponse<T> (output: string): T {
    const parsed = JSON.parse(output);
    if (parsed.error) {
        throw new Error(parsed.error.message);
    }
    return parsed.data;
}

let comquadPath: string | null = null;

async function findComquad (): Promise<string> {
    if (comquadPath) return comquadPath;

    const paths = [
        '/usr/local/bin/comquad',
        '/usr/bin/comquad',
        '/opt/comquad/comquad'
    ];

    try {
        const home = await cockpit.spawn(['sh', '-c', 'echo $HOME'], { err: 'message' });
        paths.push(`${home.trim()}/go/bin/comquad`);
        paths.push(`${home.trim()}/.local/bin/comquad`);
    } catch {
        // Ignore errors finding home
    }

    for (const path of paths) {
        try {
            await cockpit.spawn(['test', '-x', path], { err: 'message' });
            comquadPath = path;
            return path;
        } catch {
            // Not found at this path, continue
        }
    }

    comquadPath = 'comquad';
    return comquadPath;
}

// Build an Error from a cockpit.spawn rejection. Cockpit's spawn passes the
// process's stdout payload as a second argument to the catch handler; when
// comquad runs with --json, that payload is the CLI's JSON error envelope
// and carries the best error message (CKP-5).
export function errorFromSpawn (ex: unknown, data?: string): Error {
    if (data) {
        try {
            const parsed = JSON.parse(data) as { error?: { message?: string } };
            if (parsed?.error?.message) {
                return new Error(parsed.error.message);
            }
        } catch {
            // stdout payload is not the JSON error envelope
        }
    }
    const err = (typeof ex === 'object' && ex !== null ? ex : {}) as { message?: string; problem?: string };
    const message = err.message || (typeof ex === 'string' && ex !== '' ? ex : '') || 'Unknown error';
    const problem = err.problem || '';
    return new Error(`${problem ? problem + ': ' : ''}${message}`);
}

async function runComquad (args: string[], options?: { directory?: string }): Promise<string> {
    const comquad = await findComquad();
    const fullArgs = [comquad, ...args.slice(1)];
    return await new Promise<string>((resolve, reject) => {
        // cockpit.spawn rejects with (exception, stdoutData); a plain promise
        // rejects with one argument, in which case data is undefined.
        const spawned = cockpit.spawn(fullArgs, {
            ...options,
            err: 'message'
        });
        const thenable = spawned as unknown as {
            then: (onOk: (value: string) => void, onErr?: (ex: unknown, data?: string) => void) => void;
        };
        thenable.then(resolve, (ex, data) => reject(errorFromSpawn(ex, data)));
    });
}

// withProjectName appends -n <name> when an explicit project name is known
// (CKP-4): the CLI derives the project name from the working directory
// otherwise, which is wrong for projects deployed with a custom name.
function withProjectName (args: string[], projectName?: string): string[] {
    if (projectName) {
        args.push('-n', projectName);
    }
    return args;
}

export async function listProjects (): Promise<Project[]> {
    const output = await runComquad(['comquad', 'list', '--json']);
    const data = parseResponse<{ projects: Project[] }>(output);
    return data.projects;
}

export async function projectPs (projectPath: string, projectName?: string): Promise<Container[]> {
    const output = await runComquad(withProjectName(['comquad', 'ps', '--json'], projectName), { directory: projectPath });
    const data = parseResponse<{ containers: Container[] }>(output);
    return data.containers;
}

export async function viewProject (projectPath: string, projectName?: string): Promise<ViewData> {
    const output = await runComquad(withProjectName(['comquad', 'view', '--json'], projectName), { directory: projectPath });
    return parseResponse<ViewData>(output);
}

export async function viewUnit (projectPath: string, service: string, projectName?: string): Promise<UnitFile> {
    const output = await runComquad(withProjectName(['comquad', 'view', '--json', service], projectName), { directory: projectPath });
    return parseResponse<UnitFile>(output);
}

export async function startProject (projectPath: string, projectName?: string): Promise<LifecycleData> {
    const output = await runComquad(withProjectName(['comquad', 'start', '--json'], projectName), { directory: projectPath });
    return parseResponse<LifecycleData>(output);
}

export async function updateProject (projectPath: string, projectName?: string): Promise<UpData> {
    const output = await runComquad(withProjectName(['comquad', 'up', '--json', '--no-diff'], projectName), { directory: projectPath });
    return parseResponse<UpData>(output);
}

export async function stopProject (projectPath: string, projectName?: string): Promise<LifecycleData> {
    const output = await runComquad(withProjectName(['comquad', 'stop', '--json'], projectName), { directory: projectPath });
    return parseResponse<LifecycleData>(output);
}

export async function restartProject (projectPath: string, projectName?: string): Promise<LifecycleData> {
    const output = await runComquad(withProjectName(['comquad', 'restart', '--json'], projectName), { directory: projectPath });
    return parseResponse<LifecycleData>(output);
}

export async function removeProject (projectPath: string, projectName?: string, deleteVolumes: boolean = false): Promise<DownData> {
    const args = ['comquad', 'down', '--json', '-y'];
    if (deleteVolumes) {
        args.push('-d');
    }
    const output = await runComquad(withProjectName(args, projectName), { directory: projectPath });
    return parseResponse<DownData>(output);
}

export async function deployProject (projectPath: string, projectName?: string): Promise<UpData> {
    const output = await runComquad(withProjectName(['comquad', 'up', '--json', '--no-diff'], projectName), { directory: projectPath });
    return parseResponse<UpData>(output);
}

export async function dryRunProject (projectPath: string, projectName?: string): Promise<DryRunData> {
    const output = await runComquad(withProjectName(['comquad', 'up', '--json', '--dry-run'], projectName), { directory: projectPath });
    return parseResponse<DryRunData>(output);
}

export async function projectLogs (projectPath: string, service?: string, projectName?: string): Promise<LogsData> {
    const args = ['comquad', 'logs', '--json'];
    if (service) {
        args.push(service);
    }
    const output = await runComquad(withProjectName(args, projectName), { directory: projectPath });
    return parseResponse<LogsData>(output);
}

// listDirectory lists only directories (CKP-10): files would raise an
// error alert when clicked. find(1) with -type d and a trailing sort keeps
// the listing stable.
export async function listDirectory (dirPath: string): Promise<string[]> {
    const output = await cockpit.spawn(
        ['find', dirPath, '-maxdepth', '1', '-mindepth', '1', '-type', 'd', '-printf', '%f\n'],
        { err: 'message' }
    );
    return output.trim().split('\n').filter(Boolean).sort();
}

export async function checkComposeFile (dirPath: string): Promise<boolean> {
    const composeFiles = ['compose.yaml', 'compose.yml', 'docker-compose.yaml', 'docker-compose.yml', 'podman-compose.yaml', 'podman-compose.yml'];
    try {
        const files = await listDirectory(dirPath);
        return composeFiles.some(f => files.includes(f));
    } catch {
        return false;
    }
}

export async function runJob (projectPath: string, jobName: string, projectName?: string): Promise<RunData> {
    const output = await runComquad(withProjectName(['comquad', 'run', '--json', jobName], projectName), { directory: projectPath });
    return parseResponse<RunData>(output);
}
