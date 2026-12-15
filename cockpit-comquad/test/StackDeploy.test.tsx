import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { StackDeploy } from '../src/StackDeploy';
import * as client from '../src/client';

vi.mock('../src/client');

describe('StackDeploy', () => {
    const mockOnDeployComplete = vi.fn();
    const mockOnCancel = vi.fn();

    beforeEach(() => {
        vi.clearAllMocks();
        vi.mocked(client.listProjects).mockResolvedValue([]);
    });

    it('should render Deploy Stack title', () => {
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        expect(screen.getByRole('heading', { name: 'Deploy Stack' })).toBeInTheDocument();
    });

    it('should render Project Directory form', () => {
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        expect(screen.getByText('Project Directory')).toBeInTheDocument();
    });

    it('should render Browse button', () => {
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        expect(screen.getByText('Browse')).toBeInTheDocument();
    });

    it('should render Preview Changes button', () => {
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        expect(screen.getByText('Preview Changes')).toBeInTheDocument();
    });

    it('should render Cancel button', () => {
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        expect(screen.getByText('Cancel')).toBeInTheDocument();
    });

    it('should call onCancel when Cancel is clicked', async () => {
        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        await user.click(screen.getByText('Cancel'));

        expect(mockOnCancel).toHaveBeenCalled();
    });

    it('should have path input with placeholder', () => {
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        expect(screen.getByPlaceholderText('/home/user/myproject')).toBeInTheDocument();
    });

    // CKP-1: PatternFly 6 TextInput onChange delivers (event, value);
    // the old PatternFly 4 signature stored the event object, crashing
    // the next render on path.trim().
    it('should accept a typed path and enable the action buttons', async () => {
        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        const input = screen.getByPlaceholderText('/home/user/myproject');
        await user.type(input, '/home/user/myproject');

        expect(input).toHaveValue('/home/user/myproject');
        expect(screen.getByRole('button', { name: /Deploy Stack/i })).toBeEnabled();
        expect(screen.getByRole('button', { name: /Preview Changes/i })).toBeEnabled();
    });

    // CKP-1 follow-up: the Deploy view must be wrapped in an ErrorBoundary
    // like the detail view, so an unexpected render error shows a recovery
    // card instead of a blank page.
    it('should show a recovery card when the deploy view crashes', async () => {
        vi.doMock('../src/StackDeploy', () => ({
            StackDeploy: () => {
                throw new Error('boom');
            }
        }));
        await import('../src/app').then(m => {
            render(<m.App />);
        });

        await userEvent.setup().click(screen.getByRole('button', { name: 'Deploy Stack' }));

        expect(await screen.findByText(/Something went wrong/i)).toBeInTheDocument();
        vi.doUnmock('../src/StackDeploy');
        vi.resetModules();
    });

    // CKP-9: UpData.success is honoured — a failed deployment (success
    // false) shows an error instead of the success screen.
    it('should show an error when the deploy reports failure', async () => {
        vi.mocked(client.checkComposeFile).mockResolvedValue(true);
        vi.mocked(client.deployProject).mockResolvedValue({
            project: 'p', source_path: '/p', files_written: [], units_started: [], success: false
        });

        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        await user.type(screen.getByPlaceholderText('/home/user/myproject'), '/home/user/myproject');
        await user.click(screen.getByRole('button', { name: /Deploy Stack/i }));

        expect(await screen.findByText('Deployment failed')).toBeInTheDocument();
        expect(mockOnDeployComplete).not.toHaveBeenCalled();
    });

    // CKP-9: checkComposeFile is called before deploying.
    it('should refuse to deploy a directory without a compose file', async () => {
        vi.mocked(client.checkComposeFile).mockResolvedValue(false);

        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        await user.type(screen.getByPlaceholderText('/home/user/myproject'), '/home/user/myproject');
        await user.click(screen.getByRole('button', { name: /Deploy Stack/i }));

        expect(await screen.findByText(/no compose file/i)).toBeInTheDocument();
        expect(client.deployProject).not.toHaveBeenCalled();
    });

    // CKP-9: the success path reports the CLI result and still completes.
    it('should show success and complete when the deploy reports success', async () => {
        vi.mocked(client.checkComposeFile).mockResolvedValue(true);
        vi.mocked(client.deployProject).mockResolvedValue({
            project: 'p', source_path: '/p', files_written: [], units_started: [], success: true
        });

        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        await user.type(screen.getByPlaceholderText('/home/user/myproject'), '/home/user/myproject');
        await user.click(screen.getByRole('button', { name: /Deploy Stack/i }));

        expect(await screen.findByText('Stack deployed successfully')).toBeInTheDocument();
    });

    // CKP-40: Browse opens the directory picker.
    it('opens the directory picker when Browse is clicked', async () => {
        vi.mocked(client.listDirectory).mockResolvedValue([]);
        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        await user.click(screen.getByRole('button', { name: /Browse/i }));

        expect(await screen.findByText('Select Project Directory')).toBeInTheDocument();
    });

    // CKP-16: editing the path by hand clears a stale preview from a
    // different directory.
    it('clears the preview when the path is edited by hand', async () => {
        vi.mocked(client.checkComposeFile).mockResolvedValue(true);
        vi.mocked(client.dryRunProject).mockResolvedValue({
            project: 'p', target_dir: '/p', pull_strategy: 'always', has_changes: false,
            files: [{
                name: 'a.container', path: '/p/a.container', status: 'changed', diff: '-x\n+y\n'
            }]
        });

        const user = userEvent.setup();
        render(
            <StackDeploy
                onDeployComplete={mockOnDeployComplete}
                onCancel={mockOnCancel}
            />
        );

        await user.type(screen.getByPlaceholderText('/home/user/myproject'), '/home/user/myproject');
        await user.click(screen.getByRole('button', { name: /Preview Changes/i }));

        expect(await screen.findByText(/File changes/)).toBeInTheDocument();

        await user.clear(screen.getByPlaceholderText('/home/user/myproject'));
        await user.type(screen.getByPlaceholderText('/home/user/myproject'), '/other');

        expect(screen.queryByText(/File changes/)).not.toBeInTheDocument();
    });
});
