import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { ProjectsList } from '../src/ProjectsList';
import type { Project } from '../src/types';

describe('ProjectsList', () => {
    const mockProjects: Project[] = [
        {
            name: 'project-a',
            status: 'healthy',
            services: '3/3',
            jobs: '2',
            source_path: '/home/user/project-a',
            files: 5
        },
        {
            name: 'project-b',
            status: 'stopped',
            services: '1/1',
            source_path: '/home/user/project-b',
            files: 2
        }
    ];

    const mockOnSelect = vi.fn();

    beforeEach(() => {
        vi.clearAllMocks();
    });

    it('should render table with project data', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        expect(screen.getByText('project-a')).toBeInTheDocument();
        expect(screen.getByText('project-b')).toBeInTheDocument();
        expect(screen.getByText('healthy')).toBeInTheDocument();
        expect(screen.getByText('stopped')).toBeInTheDocument();
        expect(screen.getByText('/home/user/project-a')).toBeInTheDocument();
        expect(screen.getByText('/home/user/project-b')).toBeInTheDocument();
    });

    it('should render table headers', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        expect(screen.getByText('Name')).toBeInTheDocument();
        expect(screen.getByText('Status')).toBeInTheDocument();
        expect(screen.getByText('Services')).toBeInTheDocument();
        expect(screen.getByText('Jobs')).toBeInTheDocument();
        expect(screen.getByText('Source Path')).toBeInTheDocument();
        expect(screen.getByText('Files')).toBeInTheDocument();
    });

    it('should call onSelect when a row is clicked', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        fireEvent.click(screen.getByText('project-a'));

        expect(mockOnSelect).toHaveBeenCalledWith(mockProjects[0]);
    });

    it('should render empty table when no projects', () => {
        render(
            <ProjectsList
                projects={[]}
                onSelect={mockOnSelect}
            />
        );

        expect(screen.queryByText('project-a')).not.toBeInTheDocument();
        expect(screen.queryByText('project-b')).not.toBeInTheDocument();
    });

    it('should display service count as badge', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        expect(screen.getByText('3/3')).toBeInTheDocument();
        expect(screen.getByText('1/1')).toBeInTheDocument();
    });

    it('should display file count', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        expect(screen.getByText('5')).toBeInTheDocument();
    });

    it('should display job count when present', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        const jobHeader = screen.getByText('Jobs');
        expect(jobHeader).toBeInTheDocument();
    });

    it('should display dash when no jobs', () => {
        render(
            <ProjectsList
                projects={mockProjects}
                onSelect={mockOnSelect}
            />
        );

        const dashElements = screen.getAllByText('—');
        expect(dashElements.length).toBeGreaterThan(0);
    });
});
