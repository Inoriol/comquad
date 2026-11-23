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
