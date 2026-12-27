<script lang="ts">
  import { onMount } from 'svelte';
  import { t, value } from '$lib/i18n';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Link from '$lib/shared/components/display/Link.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getAuthyReport, type AuthyReportLine } from '$lib/shared/api/users';
  import { permissionName } from '$lib/plugins/users/permissions';

  let lines = $state<AuthyReportLine[] | null>(null);
  let error = $state('');

  const columns = [
    { key: 'user', label: t('User') },
    { key: 'role', label: t('Role') },
    { key: 'group', label: t('Suggested group') },
    { key: 'missing', label: t('Would lose') },
    { key: 'extra', label: t('Would gain') }
  ];

  onMount(async () => {
    try {
      lines = (await getAuthyReport()).users;
    } catch (err) {
      error = errorMessage(err, t('Failed to load users'));
    }
  });
</script>

<svelte:head>
  <title>{t('Move to IMS Authy')} | ERP System</title>
</svelte:head>

<div class="mx-auto max-w-screen-xl space-y-6 p-6">
  <div>
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Move to IMS Authy')}</h1>
    <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
      {t('These users have not signed in with IMS Authy yet. The suggested group is the one closest to their role. Put them in a group in IMS Authy, then let them sign in with it.')}
    </p>
  </div>

  {#if error}
    <Alert variant="error">{error}</Alert>
  {:else if !lines}
    <div class="flex justify-center p-12"><Spinner size="lg" /></div>
  {:else if lines.length === 0}
    <Alert variant="success">{t('Everyone has signed in with IMS Authy.')}</Alert>
  {:else}
    <Card>
      <Table {columns}>
        <tbody>
          {#each lines as line (line.id)}
            <tr>
              <td><Link class="font-medium text-primary-600 hover:text-primary-500" href="/users/{line.id}">{line.name || line.email}</Link><br /><span class="text-sm text-gray-500">{line.email}</span></td>
              <td>{value(line.role)}</td>
              <td><Badge variant="blue">{line.group}</Badge></td>
              {#each [line.missing, line.extra] as permissions}
                <td class="text-sm">{permissions.map(permissionName).join(', ') || '-'}</td>
              {/each}
            </tr>
          {/each}
        </tbody>
      </Table>
    </Card>
  {/if}
</div>
