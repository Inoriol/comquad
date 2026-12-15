// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
    Page,
    PageSection,
    Title,
    Button,
    Label,
    DescriptionList,
    DescriptionListGroup,
    DescriptionListTerm,
    DescriptionListDescription,
    Tabs,
    Tab,
    TabTitleText,
    Card,
    CardBody,
    Modal,
    ModalVariant,
    ModalHeader,
    ModalBody,
    ModalFooter,
    Alert,
    Spinner,
    EmptyState,
    EmptyStateBody,
    ExpandableSection,
    Tooltip
} from '@patternfly/react-core';
import { Table, Thead, Tr, Th, Tbody, Td } from '@patternfly/react-table';
import { ArrowLeftIcon, SyncIcon, ExternalLinkAltIcon, LockIcon, UnlockIcon, PlayIcon } from '@patternfly/react-icons';
import * as client from './client';
import { _ } from './i18n';
import { getStatusColor, translateStatus, toggleSetItem } from './utils';
import type { Project, ViewData, Container, DryRunData, Job } from './types';

interface ProjectDetailProps {
    project: Project;
    onBack: () => void;
    onRefresh: () => void;
}

export const ProjectDetail: React.FC<ProjectDetailProps> = ({ project, onBack, onRefresh }) => {
    const [activeTab, setActiveTab] = useState(0);
    const [viewData, setViewData] = useState<ViewData | null>(null);
    const [containers, setContainers] = useState<Container[]>([]);
    const [loading, setLoading] = useState(true);
    const [refreshing, setRefreshing] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [actionLoading, setActionLoading] = useState(false);
    const [actionError, setActionError] = useState<string | null>(null);
    const [deleteVolumes, setDeleteVolumes] = useState(false);
    const [confirmModal, setConfirmModal] = useState<{ open: boolean; action: string; title: string }>({
        open: false,
        action: '',
        title: ''
    });
    const [dryRun, setDryRun] = useState<DryRunData | null>(null);
    const [dryRunLoading, setDryRunLoading] = useState(false);
    const [expandedFiles, setExpandedFiles] = useState<Set<string>>(new Set());
    const [resourceModal, setResourceModal] = useState<{ open: boolean; name: string; content: string; loading: boolean }>({
        open: false,
        name: '',
        content: '',
        loading: false
    });
    const [httpsPorts, setHttpsPorts] = useState<Set<string>>(new Set());
    // CKP-19: the job name whose Run is currently in flight.
    const [runningJob, setRunningJob] = useState<string | null>(null);

    const loadData = useCallback(async () => {
        // CKP-18: on a refresh, keep the current page mounted and only flag
        // the refresh button; the initial load still shows the spinner.
        setRefreshing(true);
        if (!viewData && !error) {
            setLoading(true);
        }
        setError(null);
        try {
            const [view, ps] = await Promise.all([
                client.viewProject(project.source_path, project.name),
                client.projectPs(project.source_path, project.name)
            ]);
            setViewData(view);
            setContainers(ps);
        } catch (err) {
            setError(err instanceof Error ? err.message : _('Failed to load project details'));
        } finally {
            setLoading(false);
            setRefreshing(false);
        }
    }, [project.source_path, project.name, viewData, error]);

    useEffect(() => {
        loadData();
    }, [loadData]);

    // CKP-17: dry-run requests are counted so a stale response (from a
    // closed or re-opened modal) never overwrites the current state, and
    // errors are shown instead of being swallowed.
    const dryRunRequest = useRef(0);
    const [dryRunError, setDryRunError] = useState<string | null>(null);

    const fetchDryRun = useCallback(async () => {
        const request = ++dryRunRequest.current;
        setDryRunLoading(true);
        setDryRun(null);
        setDryRunError(null);
        try {
            const data = await client.dryRunProject(project.source_path, project.name);
            if (dryRunRequest.current !== request) {
                return;
            }
            setDryRun(data);
            const allFiles = new Set(data.files?.map(f => f.name) || []);
            setExpandedFiles(allFiles);
        } catch (err) {
            if (dryRunRequest.current !== request) {
                return;
            }
            setDryRunError(err instanceof Error ? err.message : _('Failed to compute changes'));
        } finally {
            if (dryRunRequest.current === request) {
                setDryRunLoading(false);
            }
        }
    }, [project.source_path, project.name]);

    const handleAction = async (action: 'update' | 'stop' | 'remove') => {
        setActionLoading(true);
        setActionError(null);
        try {
            switch (action) {
                case 'update':
                    await client.updateProject(project.source_path, project.name);
                    break;
                case 'stop':
                    await client.stopProject(project.source_path, project.name);
                    break;
                case 'remove':
                    await client.removeProject(project.source_path, project.name, deleteVolumes);
                    onBack();
                    return;
            }
            await loadData();
            onRefresh();
        } catch (err) {
            const fallback = err instanceof Error
                ? err.message
                : ({
                    update: _('Failed to update project'),
                    stop: _('Failed to stop project'),
                    remove: _('Failed to remove project')
                }[action] ?? _('Action failed'));
            setActionError(fallback);
        } finally {
            setActionLoading(false);
            setConfirmModal({ open: false, action: '', title: '' });
            setDeleteVolumes(false);
            setDryRun(null);
            setExpandedFiles(new Set());
        }
    };

    const openConfirmModal = (action: string, title: string) => {
        setConfirmModal({ open: true, action, title });
        if (action === 'update') {
            fetchDryRun();
        }
    };

    const closeModal = () => {
        setConfirmModal({ open: false, action: '', title: '' });
        setDryRun(null);
        setDryRunError(null);
        setExpandedFiles(new Set());
        setDeleteVolumes(false);
    };

    const toggleFile = (name: string) => toggleSetItem(setExpandedFiles, name);

    const handleResourceClick = async (resourceName: string) => {
        setResourceModal({ open: true, name: resourceName, content: '', loading: true });
        try {
            const unit = await client.viewUnit(project.source_path, resourceName, project.name);
            setResourceModal({ open: true, name: unit.filename, content: unit.content, loading: false });
        } catch {
            setResourceModal({ open: true, name: resourceName, content: _('Failed to load unit file.'), loading: false });
        }
    };

    const getPortUrl = (hostIp: string, hostPort: number, portKey: string) => {
        const resolved = (!hostIp || hostIp === '0.0.0.0' || hostIp === '::' || hostIp === '127.0.0.1')
            ? window.location.hostname
            : hostIp;
        // IPv6 host parts must be bracketed in a URL (CKP-20).
        const host = resolved.includes(':') && !resolved.startsWith('[') ? `[${resolved}]` : resolved;
        const scheme = httpsPorts.has(portKey) ? 'https' : 'http';
        return `${scheme}://${host}:${hostPort}`;
    };

    const togglePortScheme = (portKey: string) => {
        setHttpsPorts(prev => {
            const next = new Set(prev);
            if (next.has(portKey)) {
                next.delete(portKey);
            } else {
                next.add(portKey);
            }
            return next;
        });
    };

    if (loading) {
        return (
            <Page>
                <PageSection>
                    <div style={{ textAlign: 'center', padding: '2rem' }}>
                        <Spinner size='xl' />
                        <Title headingLevel='h2' size='lg' style={{ marginTop: '1rem' }}>{_('Loading project details...')}</Title>
                    </div>
                </PageSection>
            </Page>
        );
    }

    if (error) {
        return (
            <Page>
                <PageSection>
                    <Alert variant='danger' title={_('Error loading project details')}>
                        {error}
                    </Alert>
                    <Button variant='primary' onClick={onBack} style={{ marginTop: '1rem' }}>
                        {_('Back to Projects')}
                    </Button>
                </PageSection>
            </Page>
        );
    }

    return (
        <Page>
            <PageSection variant='default'>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '1rem' }}>
                        <Button variant='plain' onClick={onBack} aria-label={_('Back')}>
                            <ArrowLeftIcon />
                        </Button>
                        <Title headingLevel='h1' size='2xl'>
                            {project.name}
                        </Title>
                        <Label color={getStatusColor(viewData?.status ?? project.status)}>{translateStatus(viewData?.status ?? project.status)}</Label>
                    </div>
                    <div style={{ display: 'flex', gap: '0.5rem' }}>
                        <Button variant='plain' onClick={loadData} isDisabled={refreshing} aria-label={_('Refresh')}>
                            <SyncIcon />
                        </Button>
                        <Button
                            variant='primary'
                            onClick={() => openConfirmModal('update', _('Update Project'))}
                            isDisabled={actionLoading}
                        >
                            {_('Update')}
                        </Button>
                        <Button
                            variant='warning'
                            onClick={() => openConfirmModal('stop', _('Stop Project'))}
                            isDisabled={actionLoading}
                        >
                            {_('Stop')}
                        </Button>
                        <Button
                            variant='danger'
                            onClick={() => openConfirmModal('remove', _('Remove Project'))}
                            isDisabled={actionLoading}
                        >
                            {_('Remove')}
                        </Button>
                    </div>
                </div>
            </PageSection>

            <PageSection>
                {actionError && (
                    <Alert
                        variant='danger'
                        title={_('Action failed')}
                        actionClose={<Button variant='plain' onClick={() => setActionError(null)}>×</Button>}
                        style={{ marginBottom: '1rem' }}
                    >
                        {actionError}
                    </Alert>
                )}

                <Card>
                    <CardBody>
                        <DescriptionList isHorizontal>
                            <DescriptionListGroup>
                                <DescriptionListTerm>{_('Source Path')}</DescriptionListTerm>
                                <DescriptionListDescription>
                                    <code>{project.source_path}</code>
                                </DescriptionListDescription>
                            </DescriptionListGroup>
                            <DescriptionListGroup>
                                <DescriptionListTerm>{_('Services')}</DescriptionListTerm>
                                <DescriptionListDescription>
                                    {viewData ? viewData.services.length : project.services}
                                </DescriptionListDescription>
                            </DescriptionListGroup>
                            <DescriptionListGroup>
                                <DescriptionListTerm>{_('Files')}</DescriptionListTerm>
                                <DescriptionListDescription>{project.files}</DescriptionListDescription>
                            </DescriptionListGroup>
                        </DescriptionList>
                    </CardBody>
                </Card>

                <Tabs activeKey={activeTab} onSelect={(_, key) => setActiveTab(key as number)} style={{ marginTop: '1rem' }}>
                    <Tab eventKey={0} title={<TabTitleText>{_('Services')}</TabTitleText>}>
                        <div style={{ marginTop: '1rem' }}>
                            {viewData && viewData.services && viewData.services.length > 0
                                ? (
                                    <Table aria-label={_('Services table')} variant='compact'>
                                        <Thead>
                                            <Tr>
                                                <Th>{_('Name')}</Th>
                                                <Th>{_('Status')}</Th>
                                                <Th>{_('Image')}</Th>
                                                <Th>{_('Networks')}</Th>
                                                <Th>{_('Volumes')}</Th>
                                            </Tr>
                                        </Thead>
                                        <Tbody>
                                            {viewData.services.map((service) => (
                                                <Tr key={service.name}>
                                                    <Td dataLabel={_('Name')}>{service.name}</Td>
                                                    <Td dataLabel={_('Status')}>
                                                        <Label color={getStatusColor(service.status)}>
                                                            {translateStatus(service.status)}
                                                        </Label>
                                                    </Td>
                                                    <Td dataLabel={_('Image')}>
                                                        <code>{service.image}</code>
                                                    </Td>
                                                    <Td dataLabel={_('Networks')}>
                                                        {service.networks && service.networks.length > 0
                                                            ? service.networks.join(', ')
                                                            : '—'}
                                                    </Td>
                                                    <Td dataLabel={_('Volumes')}>
                                                        {service.volumes && service.volumes.length > 0
                                                            ? service.volumes.join(', ')
                                                            : '—'}
                                                    </Td>
                                                </Tr>
                                            ))}
                                        </Tbody>
                                    </Table>
                                )
                                : (
                                    <EmptyState>
                                        <EmptyStateBody>{_('No services found')}</EmptyStateBody>
                                    </EmptyState>
                                )}
                        </div>
                    </Tab>
                    <Tab eventKey={1} title={<TabTitleText>{_('Jobs')}</TabTitleText>}>
                        <div style={{ marginTop: '1rem' }}>
                            {viewData && viewData.jobs && viewData.jobs.length > 0
                                ? (
                                    <Table aria-label={_('Jobs table')} variant='compact'>
                                        <Thead>
                                            <Tr>
                                                <Th>{_('Name')}</Th>
                                                <Th>{_('Status')}</Th>
                                                <Th>{_('Image')}</Th>
                                                <Th>{_('Schedule')}</Th>
                                                <Th>{_('Manual')}</Th>
                                                <Th>{_('Actions')}</Th>
                                            </Tr>
                                        </Thead>
                                        <Tbody>
                                            {viewData.jobs.map((job: Job) => (
                                                <Tr key={job.name}>
                                                    <Td dataLabel={_('Name')}>{job.name}</Td>
                                                    <Td dataLabel={_('Status')}>
                                                        <Label color={getStatusColor(job.status)}>
                                                            {translateStatus(job.status)}
                                                        </Label>
                                                    </Td>
                                                    <Td dataLabel={_('Image')}>
                                                        <code>{job.image}</code>
                                                    </Td>
                                                    <Td dataLabel={_('Schedule')}>
                                                        {job.schedule || '—'}
                                                    </Td>
                                                    <Td dataLabel={_('Manual')}>
                                                        {job.manual ? _('Yes') : _('No')}
                                                    </Td>
                                                    <Td dataLabel={_('Actions')}>
                                                        {job.manual && (
                                                            <Button
                                                                variant='link'
                                                                isInline
                                                                icon={<PlayIcon />}
                                                                isLoading={runningJob === job.name}
                                                                onClick={async () => {
                                                                    setRunningJob(job.name);
                                                                    try {
                                                                        await client.runJob(project.source_path, job.name, project.name);
                                                                        await loadData();
                                                                    } catch (err) {
                                                                        setActionError(err instanceof Error ? err.message : _('Failed to run job'));
                                                                    } finally {
                                                                        setRunningJob(null);
                                                                    }
                                                                }}
                                                                isDisabled={actionLoading || runningJob !== null}
                                                            >
                                                                {runningJob === job.name ? _('Running...') : _('Run')}
                                                            </Button>
                                                        )}
                                                    </Td>
                                                </Tr>
                                            ))}
                                        </Tbody>
                                    </Table>
                                )
                                : (
                                    <EmptyState>
                                        <EmptyStateBody>{_('No jobs found')}</EmptyStateBody>
                                    </EmptyState>
                                )}
                        </div>
                    </Tab>
                    <Tab eventKey={2} title={<TabTitleText>{_('Containers')}</TabTitleText>}>
                        <div style={{ marginTop: '1rem' }}>
                            {containers && containers.length > 0
                                ? (
                                    <Table aria-label={_('Containers table')} variant='compact'>
                                        <Thead>
                                            <Tr>
                                                <Th>{_('Name')}</Th>
                                                <Th>{_('Service')}</Th>
                                                <Th>{_('State')}</Th>
                                                <Th>{_('Image')}</Th>
                                                <Th>{_('Ports')}</Th>
                                            </Tr>
                                        </Thead>
                                        <Tbody>
                                            {containers.map((container) => (
                                                <Tr key={container.name}>
                                                    <Td dataLabel={_('Name')}>{container.name}</Td>
                                                    <Td dataLabel={_('Service')}>{container.service}</Td>
                                                    <Td dataLabel={_('State')}>
                                                        <Label color={getStatusColor(container.state)}>
                                                            {translateStatus(container.state)}
                                                        </Label>
                                                    </Td>
                                                    <Td dataLabel={_('Image')}>
                                                        <code>{container.image}</code>
                                                    </Td>
                                                    <Td dataLabel={_('Ports')}>
                                                        {container.ports && container.ports.length > 0
                                                            ? container.ports.map((p, i) => {
                                                                const portKey = `${container.name}-${p.host_port}-${p.container_port}-${i}`;
                                                                const isHttps = httpsPorts.has(portKey);
                                                                return (
                                                                    <React.Fragment key={portKey}>
                                                                        {i > 0 && ', '}
                                                                        {p.host_port === 0
                                                                            ? (
                                                                                <span style={{ color: 'var(--pf-t--global--text--color--subtle)' }}>
                                                                                    {p.container_port}
                                                                                </span>
                                                                            )
                                                                            : (
                                                                                <a
                                                                                    href={getPortUrl(p.host_ip, p.host_port, portKey)}
                                                                                    target='_blank'
                                                                                    rel='noopener noreferrer'
                                                                                    style={{ textDecoration: 'none' }}
                                                                                >
                                                                                    {p.host_port}:{p.container_port}
                                                                                    <ExternalLinkAltIcon style={{ marginLeft: '0.25rem', fontSize: '0.75rem' }} />
                                                                                </a>
                                                                            )}
                                                                        <Tooltip content={isHttps ? _('Switch to http') : _('Switch to https')}>
                                                                            <Button
                                                                                variant='plain'
                                                                                isInline
                                                                                onClick={() => togglePortScheme(portKey)}
                                                                                aria-label={isHttps ? _('Switch to http') : _('Switch to https')}
                                                                                style={{ padding: '0 0.25rem', marginLeft: '0.125rem' }}
                                                                            >
                                                                                {isHttps
                                                                                    ? <LockIcon style={{ fontSize: '0.75rem' }} />
                                                                                    : <UnlockIcon style={{ fontSize: '0.75rem' }} />}
                                                                            </Button>
                                                                        </Tooltip>
                                                                    </React.Fragment>
                                                                );
                                                            })
                                                            : '—'}
                                                    </Td>
                                                </Tr>
                                            ))}
                                        </Tbody>
                                    </Table>
                                )
                                : (
                                    <EmptyState>
                                        <EmptyStateBody>{_('No containers found')}</EmptyStateBody>
                                    </EmptyState>
                                )}
                        </div>
                    </Tab>
                    <Tab eventKey={3} title={<TabTitleText>{_('Resources')}</TabTitleText>}>
                        <div style={{ marginTop: '1rem' }}>
                            {viewData && viewData.resources && viewData.resources.length > 0
                                ? (
                                    <Table aria-label={_('Resources table')} variant='compact'>
                                        <Thead>
                                            <Tr>
                                                <Th>{_('Name')}</Th>
                                                <Th>{_('Type')}</Th>
                                                <Th>{_('Info')}</Th>
                                            </Tr>
                                        </Thead>
                                        <Tbody>
                                            {viewData.resources.map((resource) => (
                                                <Tr key={resource.name}>
                                                    <Td dataLabel={_('Name')}>
                                                        <Button
                                                            variant='link'
                                                            isInline
                                                            onClick={() => handleResourceClick(resource.name)}
                                                            style={{ padding: 0 }}
                                                        >
                                                            {resource.name}
                                                        </Button>
                                                    </Td>
                                                    <Td dataLabel={_('Type')}>
                                                        <Label>{resource.type}</Label>
                                                    </Td>
                                                    <Td dataLabel={_('Info')}>{resource.info || '—'}</Td>
                                                </Tr>
                                            ))}
                                        </Tbody>
                                    </Table>
                                )
                                : (
                                    <EmptyState>
                                        <EmptyStateBody>{_('No resources found')}</EmptyStateBody>
                                    </EmptyState>
                                )}
                        </div>
                    </Tab>
                </Tabs>
            </PageSection>

            <Modal
                variant={ModalVariant.large}
                isOpen={confirmModal.open}
                onClose={closeModal}
            >
                <ModalHeader title={confirmModal.title} />
                <ModalBody>
                    <div style={{ fontSize: '1.1rem', padding: '0.5rem 0' }}>
                        {confirmModal.action === 'update' && _('Are you sure you want to update project ${name}?', { name: project.name })}
                        {confirmModal.action === 'stop' && _('Are you sure you want to stop project ${name}?', { name: project.name })}
                        {confirmModal.action === 'remove' && _('Are you sure you want to remove project ${name}?', { name: project.name })}
                    </div>
                    {confirmModal.action === 'remove' && (
                        <div style={{ marginTop: '0.5rem' }}>
                            <label style={{ display: 'flex', alignItems: 'center', cursor: 'pointer' }}>
                                <input
                                    type='checkbox'
                                    checked={deleteVolumes}
                                    onChange={(e) => setDeleteVolumes(e.target.checked)}
                                    style={{ marginRight: '0.5rem' }}
                                />
                                {_('Delete volumes')}
                            </label>
                        </div>
                    )}
                    {confirmModal.action === 'update' && (
                        <div style={{ marginTop: '1rem' }}>
                            {dryRunError && (
                                <Alert
                                    variant='warning'
                                    title={_('Failed to compute changes')}
                                    isInline
                                    isPlain
                                    style={{ marginBottom: '0.75rem' }}
                                >
                                    {dryRunError}
                                </Alert>
                            )}
                            {dryRunLoading && (
                                <div style={{ textAlign: 'center', padding: '1rem' }}>
                                    <Spinner size='md' />
                                    <div style={{ marginTop: '0.5rem' }}>{_('Computing changes...')}</div>
                                </div>
                            )}
                            {dryRun && !dryRunLoading && (
                                <div>
                                    {dryRun.images && dryRun.images.length > 0 && (
                                        <div style={{ marginBottom: '0.75rem' }}>
                                            <strong>{_('Images:')}</strong>
                                            <ul style={{ margin: '0.25rem 0', paddingLeft: '1.5rem', fontSize: '0.875rem' }}>
                                                {dryRun.images.map(img => (
                                                    <li key={img.name}>
                                                        <code>{img.name}</code> — {img.ref} ({img.action})
                                                    </li>
                                                ))}
                                            </ul>
                                        </div>
                                    )}
                                    {dryRun.builds && dryRun.builds.length > 0 && (
                                        <div style={{ marginBottom: '0.75rem' }}>
                                            <strong>{_('Builds:')}</strong>
                                            <ul style={{ margin: '0.25rem 0', paddingLeft: '1.5rem', fontSize: '0.875rem' }}>
                                                {dryRun.builds.map(b => (
                                                    <li key={b.name}>
                                                        <code>{b.name}</code> — {b.image_tag}
                                                    </li>
                                                ))}
                                            </ul>
                                        </div>
                                    )}
                                    {!dryRun.has_changes && (
                                        <Alert variant='info' title={_('No changes')} isInline isPlain>
                                            {_('Quadlet files are up to date.')}
                                        </Alert>
                                    )}
                                    {dryRun.files && dryRun.files.length > 0 && (
                                        <div>
                                            <strong>{_('File changes (${count}):', { count: dryRun.files.length })}</strong>
                                            <div style={{ marginTop: '0.5rem', maxHeight: '300px', overflow: 'auto' }}>
                                                {dryRun.files.map(file => (
                                                    <ExpandableSection
                                                        key={file.name}
                                                        toggleText={`${translateStatus(file.status)} ${file.name}`}
                                                        isExpanded={expandedFiles.has(file.name)}
                                                        onToggle={() => toggleFile(file.name)}
                                                        style={{ marginBottom: '0.25rem' }}
                                                    >
                                                        <pre style={{
                                                            background: 'var(--pf-t--global--background--color--secondary--default)',
                                                            padding: '0.5rem',
                                                            borderRadius: '4px',
                                                            overflow: 'auto',
                                                            maxHeight: '200px',
                                                            fontSize: '0.75rem',
                                                            lineHeight: '1.4',
                                                            whiteSpace: 'pre-wrap',
                                                            wordBreak: 'break-all'
                                                        }}
                                                        >
                                                            {file.status === 'created' && file.new_content
                                                                ? file.new_content
                                                                : file.diff}
                                                        </pre>
                                                    </ExpandableSection>
                                                ))}
                                            </div>
                                        </div>
                                    )}
                                </div>
                            )}
                        </div>
                    )}
                </ModalBody>
                <ModalFooter>
                    <Button
                        key='cancel'
                        variant='link'
                        onClick={closeModal}
                        isDisabled={actionLoading}
                    >
                        {_('Cancel')}
                    </Button>
                    <Button
                        key='confirm'
                        variant={confirmModal.action === 'remove' ? 'danger' : confirmModal.action === 'stop' ? 'warning' : 'primary'}
                        onClick={() => handleAction(confirmModal.action as 'update' | 'stop' | 'remove')}
                        isLoading={actionLoading}
                        isDisabled={actionLoading || (confirmModal.action === 'update' && dryRunLoading)}
                    >
                        {confirmModal.action === 'remove' ? _('Remove') : confirmModal.action === 'stop' ? _('Stop') : _('Update')}
                    </Button>
                </ModalFooter>
            </Modal>

            <Modal
                variant={ModalVariant.large}
                isOpen={resourceModal.open}
                onClose={() => setResourceModal({ open: false, name: '', content: '', loading: false })}
            >
                <ModalHeader title={resourceModal.name} />
                <ModalBody>
                    {resourceModal.loading
                        ? (
                            <div style={{ textAlign: 'center', padding: '2rem' }}>
                                <Spinner size='lg' />
                            </div>
                        )
                        : (
                            <pre style={{
                                background: 'var(--pf-t--global--background--color--secondary--default)',
                                padding: '1rem',
                                borderRadius: '4px',
                                overflow: 'auto',
                                maxHeight: '500px',
                                fontSize: '0.8125rem',
                                lineHeight: '1.5',
                                whiteSpace: 'pre-wrap',
                                wordBreak: 'break-all'
                            }}
                            >
                                {resourceModal.content}
                            </pre>
                        )}
                </ModalBody>
                <ModalFooter>
                    <Button
                        variant='primary'
                        onClick={() => setResourceModal({ open: false, name: '', content: '', loading: false })}
                    >
                        {_('Close')}
                    </Button>
                </ModalFooter>
            </Modal>
        </Page>
    );
};
