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
                        },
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
                    return Promise.reject('');
                }
                return Promise.reject(new Error('no comquad found'));
            });

            await expect(client.listProjects()).rejects.toThrow('Unknown error');
        });

        it('should not show "[object Object]" for object exceptions', async () => {
            mockCockpit.spawn.mockImplementation((args: string[]) => {
                if (args[0] === 'comquad') {
                    return Promise.reject({ problem: 'process-failed', message: '' });
                }
                return Promise.reject(new Error('no comquad found'));
            });

            await expect(client.listProjects()).rejects.toThrow('process-failed');
            await expect(client.listProjects()).rejects.not.toThrow('[object Object]');
        });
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
