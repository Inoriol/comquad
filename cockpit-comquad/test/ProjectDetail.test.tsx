import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { ProjectDetail } from '../src/ProjectDetail';
import * as client from '../src/client';
import type { Project, ViewData, Container, RunData } from '../src/types';

vi.mock('../src/client');

describe('ProjectDetail', () => {
    const mockProject: Project = {
        name: 'test-project',
        status: 'healthy',
        services: '2/2',
        source_path: '/home/user/test',
        files: 5
    };

    const mockViewData: ViewData = {
        project: 'test-project',
        source_path: '/home/user/test',
        status: 'healthy',
        services: [
            { name: 'web', status: 'running', image: 'nginx', networks: ['default'], volumes: ['/data'] },
            { name: 'db', status: 'running', image: 'postgres', networks: ['default'], volumes: [] }
        ],
        resources: [
            { name: 'default', type: 'network', info: 'bridge' },
            { name: 'data', type: 'volume', info: 'local' }
        ]
    };

    const mockContainers: Container[] = [
        {
            name: 'web',
            service: 'web',
            state: 'running',
            image: 'nginx',
            command: 'nginx',
            type: 'service',
            status: 'Up 5 minutes',
            created_at: '2026-01-01T00:00:00Z',
            ports: [{ protocol: 'tcp', host_ip: '0.0.0.0', host_port: 8080, container_port: 80 }]
        },
        {
            name: 'db',
            service: 'db',
            state: 'running',
            image: 'postgres',
            command: 'postgres',
            type: 'service',
            status: 'Up 5 minutes',
            created_at: '2026-01-01T00:00:00Z',
            ports: []
        }
    ];

    const mockOnBack = vi.fn();
    const mockOnRefresh = vi.fn();

    beforeEach(() => {
        vi.clearAllMocks();
        vi.mocked(client.viewProject).mockResolvedValue(mockViewData);
        vi.mocked(client.projectPs).mockResolvedValue(mockContainers);
    });

    it('should render project name', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('test-project')).toBeInTheDocument();
        });
    });

    it('should render project status', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getAllByText('running').length).toBeGreaterThan(0);
        });
    });

    it('should render source path', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('/home/user/test')).toBeInTheDocument();
        });
    });

    it('should render action buttons', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Update')).toBeInTheDocument();
            expect(screen.getByText('Stop')).toBeInTheDocument();
            expect(screen.getByText('Remove')).toBeInTheDocument();
        });
    });

    it('should render Back button', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByLabelText('Back')).toBeInTheDocument();
        });
    });

    it('should call onBack when Back is clicked', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByLabelText('Back')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByLabelText('Back'));

        expect(mockOnBack).toHaveBeenCalled();
    });

    it('should render Services tab with service data', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getAllByText('web').length).toBeGreaterThan(0);
            expect(screen.getAllByText('nginx').length).toBeGreaterThan(0);
            expect(screen.getAllByText('postgres').length).toBeGreaterThan(0);
        });
    });

    it('should render Containers tab', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Containers')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Containers'));

        await waitFor(() => {
            expect(screen.getAllByText('web').length).toBeGreaterThan(0);
        });
    });

    it('should render Resources tab', async () => {
        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Resources')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Resources'));

        await waitFor(() => {
            expect(screen.getAllByText('default').length).toBeGreaterThan(0);
            expect(screen.getByText('network')).toBeInTheDocument();
        });
    });

    it('should show loading state initially', () => {
        vi.mocked(client.viewProject).mockImplementation(
            () => new Promise(() => {})
        );

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        expect(screen.getByText('Loading project details...')).toBeInTheDocument();
    });

    it('should show error state on fetch failure', async () => {
        vi.mocked(client.viewProject).mockRejectedValue(new Error('Fetch failed'));

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Error loading project details')).toBeInTheDocument();
            expect(screen.getByText('Fetch failed')).toBeInTheDocument();
        });
    });

    it('should show Back to Projects button on error', async () => {
        vi.mocked(client.viewProject).mockRejectedValue(new Error('Fetch failed'));

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Back to Projects')).toBeInTheDocument();
        });
    });

    it('should show No services found when services list is empty', async () => {
        vi.mocked(client.viewProject).mockResolvedValue({
            ...mockViewData,
            services: []
        });

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('No services found')).toBeInTheDocument();
        });
    });

    it('should show No containers found when containers list is empty', async () => {
        vi.mocked(client.projectPs).mockResolvedValue([]);

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Containers')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Containers'));

        await waitFor(() => {
            expect(screen.getByText('No containers found')).toBeInTheDocument();
        });
    });

    it('should show No resources found when resources list is empty', async () => {
        vi.mocked(client.viewProject).mockResolvedValue({
            ...mockViewData,
            resources: []
        });

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Resources')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Resources'));

        await waitFor(() => {
            expect(screen.getByText('No resources found')).toBeInTheDocument();
        });
    });

    // CKP-8: the header badge must reflect the fresh view data, not the
    // stale status from the projects list prop.
    it('should show the view-data status in the header badge', async () => {
        vi.mocked(client.viewProject).mockResolvedValue({
            ...mockViewData,
            status: 'stopped'
        });

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getAllByText('stopped').length).toBeGreaterThan(0);
        });
    });

    // CKP-18: a refresh must not replace the page with a spinner while data
    // is reloading.
    it('should keep the page mounted during a refresh', async () => {
        const pending: { resolve: ((v: ViewData) => void) | null } = { resolve: null };
        vi.mocked(client.viewProject)
            .mockResolvedValueOnce(mockViewData)
            .mockImplementationOnce(() => new Promise<ViewData>((resolve) => { pending.resolve = resolve; }));

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getAllByText('web').length).toBeGreaterThan(0);
        });

        fireEvent.click(screen.getByLabelText('Refresh'));

        await waitFor(() => {
            expect(screen.getByLabelText('Refresh')).toBeDisabled();
        });
        // The page content is still rendered while the refresh runs.
        expect(screen.getAllByText('web').length).toBeGreaterThan(0);

        pending.resolve?.(mockViewData);
        await waitFor(() => {
            expect(screen.getByLabelText('Refresh')).toBeEnabled();
        });
    });

    // CKP-17: dry-run preview errors are shown instead of being swallowed.
    it('should show a dry-run error in the update modal', async () => {
        vi.mocked(client.dryRunProject).mockRejectedValue(new Error('preview failed'));

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Update')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Update'));

        await waitFor(() => {
            expect(screen.getByText('preview failed')).toBeInTheDocument();
        });
    });

    // CKP-17: the confirm button is disabled while the preview computes.
    it('should disable the update confirm button while the preview loads', async () => {
        vi.mocked(client.dryRunProject).mockImplementation(() => new Promise(() => {}));

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Update')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Update'));

        await waitFor(() => {
            expect(screen.getByText('Computing changes...')).toBeInTheDocument();
        });

        const confirmButtons = screen.getAllByText('Update');
        // The last one is the modal footer confirm button.
        const confirmButton = confirmButtons[confirmButtons.length - 1].closest('button');
        expect(confirmButton).toBeDisabled();
    });

    // CKP-40: the action modals open with the right content.
    describe('action modals (CKP-40)', () => {
        it('opens the stop confirmation dialog', async () => {
            render(
                <ProjectDetail
                    project={mockProject}
                    onBack={mockOnBack}
                    onRefresh={mockOnRefresh}
                />
            );

            await waitFor(() => {
                expect(screen.getByText('Stop')).toBeInTheDocument();
            });
            fireEvent.click(screen.getAllByText('Stop')[0].closest('button')!);

            expect(await screen.findByText(/Are you sure you want to stop project test-project\?/)).toBeInTheDocument();
        });

        it('opens the remove dialog with a delete-volumes checkbox', async () => {
            render(
                <ProjectDetail
                    project={mockProject}
                    onBack={mockOnBack}
                    onRefresh={mockOnRefresh}
                />
            );

            await waitFor(() => {
                expect(screen.getByText('Remove')).toBeInTheDocument();
            });
            fireEvent.click(screen.getAllByText('Remove')[0].closest('button')!);

            expect(await screen.findByText(/Are you sure you want to remove project test-project\?/)).toBeInTheDocument();
            expect(screen.getByText('Delete volumes')).toBeInTheDocument();
        });

        it('shows the dry-run preview in the update dialog', async () => {
            vi.mocked(client.dryRunProject).mockResolvedValue({
                project: 'p', target_dir: '/p', pull_strategy: 'always', has_changes: true,
                files: [{ name: 'cq-p-web.container', path: '/p', status: 'changed', diff: '-Image=old\n+Image=new\n' }]
            });

            render(
                <ProjectDetail
                    project={mockProject}
                    onBack={mockOnBack}
                    onRefresh={mockOnRefresh}
                />
            );

            await waitFor(() => {
                expect(screen.getByText('Update')).toBeInTheDocument();
            });
            fireEvent.click(screen.getAllByText('Update')[0].closest('button')!);

            expect(await screen.findByText(/File changes \(1\):/)).toBeInTheDocument();
            expect(screen.getByText(/cq-p-web\.container/)).toBeInTheDocument();
        });
    });

    // CKP-40: clicking a resource shows the unit file content.
    it('opens the resource modal with the unit file content', async () => {
        vi.mocked(client.viewUnit).mockResolvedValue({ filename: 'cq-p-data.volume', content: '[Volume]\n' });

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Resources')).toBeInTheDocument();
        });
        fireEvent.click(screen.getByText('Resources'));

        await waitFor(() => {
            expect(screen.getAllByText('data').length).toBeGreaterThan(0);
        });
        fireEvent.click(screen.getAllByText('data')[0]);

        expect(await screen.findByText('[Volume]')).toBeInTheDocument();
        expect(screen.getByText('cq-p-data.volume')).toBeInTheDocument();
    });

    // CKP-20: a loopback host IP opens on the browser's machine, IPv6 is
    // bracketed, and a port without a host port is not a link.
    describe('port links (CKP-20)', () => {
        it.each([
            ['0.0.0.0', 8080, window.location.hostname],
            ['127.0.0.1', 8080, window.location.hostname],
            ['fe80::1', 8080, '[fe80::1]']
        ])('uses %s as %s in the href', async (hostIp, _port, wantHost) => {
            vi.mocked(client.projectPs).mockResolvedValue([
                { ...mockContainers[0], ports: [{ protocol: 'tcp', host_ip: hostIp as string, host_port: 8080, container_port: 80 }] }
            ]);

            render(
                <ProjectDetail
                    project={mockProject}
                    onBack={mockOnBack}
                    onRefresh={mockOnRefresh}
                />
            );

            await waitFor(() => {
                expect(screen.getByText('Containers')).toBeInTheDocument();
            });
            fireEvent.click(screen.getByText('Containers'));

            await waitFor(() => {
                const link = screen.getByText('8080:80').closest('a');
                expect(link).not.toBeNull();
                expect((link as HTMLAnchorElement).href).toContain(`${wantHost}:8080`);
            });
        });

        it('renders plain text when host_port is 0', async () => {
            vi.mocked(client.projectPs).mockResolvedValue([
                { ...mockContainers[0], ports: [{ protocol: 'tcp', host_ip: '0.0.0.0', host_port: 0, container_port: 80 }] }
            ]);

            render(
                <ProjectDetail
                    project={mockProject}
                    onBack={mockOnBack}
                    onRefresh={mockOnRefresh}
                />
            );

            await waitFor(() => {
                expect(screen.getByText('Containers')).toBeInTheDocument();
            });
            fireEvent.click(screen.getByText('Containers'));

            await waitFor(() => {
                expect(screen.getByText('80')).toBeInTheDocument();
            });
            // The container port is plain text, not a link.
            expect(screen.queryByText('80')?.closest('a') ?? null).toBeNull();
            expect(screen.queryByText(/8080/)).not.toBeInTheDocument();
        });
    });

    // CKP-19: the job Run button is disabled while running and reports the
    // result.
    it('disables the job Run button while a run is in flight', async () => {
        vi.mocked(client.viewProject).mockResolvedValue({
            ...mockViewData,
            jobs: [{ name: 'backup', status: 'never-run', image: 'backup', manual: true }]
        });
        vi.mocked(client.runJob).mockImplementation(() => new Promise<RunData>(() => {}));

        render(
            <ProjectDetail
                project={mockProject}
                onBack={mockOnBack}
                onRefresh={mockOnRefresh}
            />
        );

        await waitFor(() => {
            expect(screen.getByText('Jobs')).toBeInTheDocument();
        });
        fireEvent.click(screen.getByText('Jobs'));

        await waitFor(() => {
            expect(screen.getByText('Run')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByText('Run'));

        await waitFor(() => {
            expect(screen.getByText('Running...')).toBeInTheDocument();
        });
        expect(screen.getByRole('button', { name: /Running/i })).toBeDisabled();
        expect(client.runJob).toHaveBeenCalledTimes(1);
    });
});
