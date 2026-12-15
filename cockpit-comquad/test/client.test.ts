import { describe, it, expect, vi, beforeEach } from 'vitest';
import * as client from '../src/client';

describe('client', () => {
    const mockCockpit = (globalThis as any).cockpit;

    beforeEach(() => {
        vi.clearAllMocks();
        mockCockpit.spawn.mockReset();
    });

    describe('listDirectory', () => {
        it('should parse directory listing', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('dir1\ndir2\ndir3\n');

            const result = await client.listDirectory('/home/user');

            expect(result).toEqual(['dir1', 'dir2', 'dir3']);
        });

        // CKP-10: only directories are listed (no files) and the result is
        // sorted, via find(1) instead of ls.
        it('should list only directories with find', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('b-dir\na-dir\n');

            const result = await client.listDirectory('/home/user');

            const args = mockCockpit.spawn.mock.calls[0][0] as string[];
            expect(args[0]).toBe('find');
            expect(args).toContain('-type');
            expect(args).toContain('d');
            expect(args).toContain('-maxdepth');
            expect(result).toEqual(['a-dir', 'b-dir']);
        });

        it('should filter empty lines', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('dir1\n\ndir2\n\n');

            const result = await client.listDirectory('/home/user');

            expect(result).toEqual(['dir1', 'dir2']);
        });

        it('should handle single entry', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('single-file\n');

            const result = await client.listDirectory('/home/user');

            expect(result).toEqual(['single-file']);
        });

        it('should handle empty directory', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('\n');

            const result = await client.listDirectory('/home/user');

            expect(result).toEqual([]);
        });
    });

    describe('listProjects', () => {
        it('should parse the projects list', async () => {
            mockCockpit.spawn.mockImplementation((args: string[]) => {
                if (args[0] === 'comquad') {
                    return Promise.resolve(JSON.stringify({ version: '1.0', data: { projects: [{ name: 'p1', status: 'running' }] } }));
                }
                return Promise.reject(new Error('no comquad found'));
            });

            const result = await client.listProjects();

            expect(result).toEqual([{ name: 'p1', status: 'running' }]);
        });

        it('should use the CLI JSON error envelope message (CKP-5)', async () => {
            mockCockpit.spawn.mockImplementation((args: string[]) => {
                if (args[0] === 'comquad') {
                    // Cockpit-style rejection: (exception, stdout payload)
                    return {
                        then: (_ok: unknown, err: (ex: unknown, data: string) => void) => {
                            err({ problem: 'process-failed' }, JSON.stringify({
                                version: '1.0',
                                error: { code: 'COMMAND_FAILED', message: 'project comquad is not deployed' }
                            }));
                        }
                    };
                }
                return Promise.reject(new Error('no comquad found'));
            });

            await expect(client.listProjects()).rejects.toThrow('project comquad is not deployed');
        });

        it('should fall back to the exception message without payload', async () => {
            mockCockpit.spawn.mockImplementation((args: string[]) => {
                if (args[0] === 'comquad') {
                    return Promise.reject(new Error('Permission denied'));
                }
                return Promise.reject(new Error('no comquad found'));
            });

            await expect(client.listProjects()).rejects.toThrow('Permission denied');
        });

        it('should fall back to Unknown error for empty rejections', async () => {
            mockCockpit.spawn.mockImplementation((args: string[]) => {
                if (args[0] === 'comquad') {
                    return Promise.reject(new Error(''));
                }
                return Promise.reject(new Error('no comquad found'));
            });

            await expect(client.listProjects()).rejects.toThrow('Unknown error');
        });

        it('should not show "[object Object]" for object exceptions', async () => {
            mockCockpit.spawn.mockImplementation((args: string[]) => {
                if (args[0] === 'comquad') {
                    const fake = new Error('') as Error & { problem?: string };
                    fake.problem = 'process-failed';
                    return Promise.reject(fake);
                }
                return Promise.reject(new Error('no comquad found'));
            });

            await expect(client.listProjects()).rejects.toThrow('process-failed');
            await expect(client.listProjects()).rejects.not.toThrow('[object Object]');
        });
    });

    describe('project commands pass --name (CKP-4)', () => {
        const findOK = (mock: any, resolveWith: string) => {
            mock.mockImplementation((args: string[]) => {
                if (args[0] === 'test' && args.includes('-x')) {
                    return Promise.resolve('');
                }
                return Promise.resolve(resolveWith);
            });
        }; const lastArgs = (mock: any) => mock.mock.calls[mock.mock.calls.length - 1][0] as string[];

        it('ps passes -n <project> with cwd', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: { containers: [] } }));
            await client.projectPs('/srv/proj', 'myproject');
            const args = lastArgs(mockCockpit.spawn);
            expect(args).toContain('-n');
            expect(args[args.indexOf('-n') + 1]).toBe('myproject');
            expect(args).toContain('ps');
        });

        it('view passes -n <project>', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: {} }));
            await client.viewProject('/srv/proj', 'myproject');
            expect(lastArgs(mockCockpit.spawn)).toContain('myproject');
            const args = lastArgs(mockCockpit.spawn);
            expect(args[args.indexOf('-n') + 1]).toBe('myproject');
        });

        it('start/stop/restart pass -n <project>', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: { success: true } }));
            await client.stopProject('/srv/proj', 'myproject');
            expect(lastArgs(mockCockpit.spawn)[lastArgs(mockCockpit.spawn).indexOf('-n') + 1]).toBe('myproject');
        });

        it('down passes -n <project> and -d when volumes are removed', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: { success: true } }));
            await client.removeProject('/srv/proj', 'myproject', true);
            const args = lastArgs(mockCockpit.spawn);
            expect(args[args.indexOf('-n') + 1]).toBe('myproject');
            expect(args).toContain('-d');
        });

        it('up (deploy/update) passes -n <project>', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: { success: true } }));
            await client.updateProject('/srv/proj', 'myproject');
            expect(lastArgs(mockCockpit.spawn)[lastArgs(mockCockpit.spawn).indexOf('-n') + 1]).toBe('myproject');
            await client.deployProject('/srv/proj', 'myproject');
            expect(lastArgs(mockCockpit.spawn)[lastArgs(mockCockpit.spawn).indexOf('-n') + 1]).toBe('myproject');
        });

        it('dry-run passes -n <project>', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: {} }));
            await client.dryRunProject('/srv/proj', 'myproject');
            expect(lastArgs(mockCockpit.spawn)[lastArgs(mockCockpit.spawn).indexOf('-n') + 1]).toBe('myproject');
        });

        it('run passes -n <project>', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: {} }));
            await client.runJob('/srv/proj', 'backup', 'myproject');
            const args = lastArgs(mockCockpit.spawn);
            expect(args[args.indexOf('-n') + 1]).toBe('myproject');
            expect(args).toContain('backup');
        });

        it('omits -n when no project name is given', async () => {
            findOK(mockCockpit.spawn, JSON.stringify({ version: '1.0', data: {} }));
            await client.projectPs('/srv/proj');
            expect(lastArgs(mockCockpit.spawn)).not.toContain('-n');
        });
    });

    // CKP-29: a missing comquad binary must not be cached forever — the
    // probe runs again on the next call so installing it later works
    // without a page reload. A fresh module instance is used because the
    // resolved-path cache persists across tests otherwise.
    it('does not cache the PATH fallback when no binary is found', async () => {
        vi.resetModules();
        const fresh = await import('../src/client');
        mockCockpit.spawn.mockRejectedValue(new Error('not found'));

        await expect(fresh.listProjects()).rejects.toThrow('not found');
        await expect(fresh.listProjects()).rejects.toThrow('not found');

        const probeCalls = mockCockpit.spawn.mock.calls.filter(
            (c: string[][]) => c[0][0] === 'test'
        );
        // Two full probe runs (5-7 candidates each), not one.
        expect(probeCalls.length).toBeGreaterThan(4);
        vi.resetModules();
    });

    // CKP-39: a found binary path IS cached — the second call reuses it
    // without probing again.
    it('caches a found comquad path', async () => {
        vi.resetModules();
        const fresh = await import('../src/client');
        mockCockpit.spawn.mockImplementation((args: string[]) => {
            if (args[0] === 'test' && args.includes('-x')) {
                return Promise.resolve('');
            }
            return Promise.resolve(JSON.stringify({ version: '1.0', data: { projects: [] } }));
        });

        await fresh.listProjects();
        await fresh.listProjects();

        const probeCalls = mockCockpit.spawn.mock.calls.filter(
            (c: string[][]) => c[0][0] === 'test'
        );
        // One probe run on the first call; the second call reuses the
        // cached path without probing.
        expect(probeCalls.length).toBe(1);
        // The actual CLI call used the found absolute path.
        const runCall = mockCockpit.spawn.mock.calls.find(
            (c: string[][]) => c[0].includes('list')
        );
        expect((runCall as string[][])[0][0]).toBe('/usr/local/bin/comquad');
        vi.resetModules();
    });

    // CKP-39: argument construction for the exported project commands.
    it('constructs the expected argv for viewUnit and dryRunProject', async () => {
        mockCockpit.spawn.mockImplementation((args: string[]) => {
            if (args[0] === 'test' && args.includes('-x')) {
                return Promise.resolve('');
            }
            return Promise.resolve(JSON.stringify({ version: '1.0', data: {} }));
        });

        await client.viewUnit('/srv/proj', 'web', 'myproject');
        let args = mockCockpit.spawn.mock.calls[mockCockpit.spawn.mock.calls.length - 1][0];
        expect(args).toEqual(expect.arrayContaining(['view', '--json', 'web', '-n', 'myproject']));

        await client.dryRunProject('/srv/proj', 'myproject');
        args = mockCockpit.spawn.mock.calls[mockCockpit.spawn.mock.calls.length - 1][0];
        expect(args).toEqual(expect.arrayContaining(['up', '--json', '--dry-run', '-n', 'myproject']));
    });

    describe('checkComposeFile', () => {
        it('should return true when compose.yaml exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('compose.yaml\nother-file.txt\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(true);
        });

        it('should return true when compose.yml exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('compose.yml\nother-file.txt\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(true);
        });

        it('should return true when docker-compose.yaml exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('docker-compose.yaml\nother-file.txt\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(true);
        });

        it('should return true when docker-compose.yml exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('docker-compose.yml\nother-file.txt\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(true);
        });

        it('should return true when podman-compose.yaml exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('podman-compose.yaml\nother-file.txt\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(true);
        });

        it('should return true when podman-compose.yml exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('podman-compose.yml\nother-file.txt\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(true);
        });

        it('should return false when no compose file exists', async () => {
            mockCockpit.spawn.mockResolvedValueOnce('other-file.txt\nreadme.md\n');

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(false);
        });

        it('should return false on error', async () => {
            mockCockpit.spawn.mockRejectedValueOnce(new Error('Permission denied'));

            const result = await client.checkComposeFile('/home/user/test');

            expect(result).toBe(false);
        });
    });
});
