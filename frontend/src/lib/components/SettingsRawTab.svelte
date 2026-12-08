<script>
  /**
   * SettingsRawTab — the "get into the file and fix it" escape hatch.
   *
   * Shows the whole config.json as monospaced JSON. Secrets arrive
   * masked from the backend and a round-tripped mask never overwrites
   * the stored secret. Unknown keys (from a hand-edited file) survive
   * saves untouched. Validation is server-side and all-or-nothing: any
   * problem returns 400 with the full reason list and nothing is
   * persisted, so what the operator sees below is exactly what to fix.
   */
  import { api } from '$lib/stores/auth.svelte.js';
  import { toast } from '$lib/components/ui/toast';
  import { Button } from '$lib/components/ui/button';
  import Icon from '$lib/components/Icon.svelte';
  import { t } from '../../lib/i18n.svelte.js';

  let { onsaved = null } = $props();

  let raw = $state('');
  let loading = $state(true);
  let saving = $state(false);
  let problems = $state([]); // recovery problems reported by the backend
  let fieldErrors = $state({}); // key -> reason from a rejected save
  let saveError = $state(''); // parse/other error text

  function pretty(values) {
    try {
      return JSON.stringify(values, null, 2);
    } catch {
      return '';
    }
  }

  async function reload() {
    loading = true;
    saveError = '';
    fieldErrors = {};
    try {
      const g = await api.getSettingsRaw();
      raw = pretty(g.values);
      problems = g.problems || [];
    } catch (err) {
      saveError = err.message;
      toast.error(t('settings.rawLoadFailed', { error: err.message }));
    } finally {
      loading = false;
    }
  }

  async function save() {
    saveError = '';
    fieldErrors = {};
    let parsed;
    try {
      parsed = JSON.parse(raw);
    } catch (err) {
      saveError = err.message;
      return;
    }
    if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
      saveError = t('settings.rawMustBeObject');
      return;
    }
    saving = true;
    try {
      const resp = await api.putSettingsRaw(parsed);
      if (resp.failed && Object.keys(resp.failed).length > 0) {
        fieldErrors = resp.failed;
        toast.error(t('settings.rawRejected'));
        return;
      }
      problems = resp.problems || [];
      toast.success(t('settings.rawSaved'));
      if (onsaved) await onsaved();
      await reload();
    } catch (err) {
      // A 400 carries {failed:{key:reason}} for schema violations or an
      // {error: "..."} message for a syntax problem.
      if (err?.data?.failed && Object.keys(err.data.failed).length > 0) {
        fieldErrors = err.data.failed;
      } else {
        saveError = err.message;
      }
      toast.error(t('settings.rawRejected'));
    } finally {
      saving = false;
    }
  }

  const errorEntries = $derived(Object.entries(fieldErrors));

  reload();
</script>

<div class="space-y-4">
  {#if problems.length > 0}
    <div class="border border-warning/40 bg-warning/10 rounded-lg p-4">
      <p class="text-sm font-medium">{t('settings.rawProblemsTitle')}</p>
      <ul class="mt-2 space-y-1">
        {#each problems as p (p.kind + ':' + (p.key || p.file || ''))}
          <li class="text-xs text-muted-foreground font-mono break-all">
            {p.key || p.file || p.kind}
            — {p.message}
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  <p class="text-xs text-muted-foreground">{t('settings.rawHint')}</p>

  {#if loading}
    <p class="text-sm text-muted-foreground">{t('common.loading')}</p>
  {:else}
    <textarea
      class="w-full h-[28rem] p-3 rounded-md bg-muted/30 border border-border font-mono text-xs leading-relaxed text-foreground focus:outline-none focus:ring-1 focus:ring-accent resize-y"
      spellcheck="false"
      bind:value={raw}
      aria-label={t('settings.rawTab')}
    ></textarea>

    {#if saveError}
      <div class="rounded-md border border-destructive/40 bg-destructive/10 p-3">
        <p class="text-xs font-mono text-destructive break-all whitespace-pre-wrap">{saveError}</p>
      </div>
    {/if}

    {#if errorEntries.length > 0}
      <div class="rounded-md border border-destructive/40 bg-destructive/10 p-3">
        <p class="text-sm font-medium text-destructive">{t('settings.rawProblemsTitle')}</p>
        <ul class="mt-2 space-y-1">
          {#each errorEntries as [key, msg] (key)}
            <li class="text-xs font-mono break-all">
              <span class="text-foreground">{key}</span>
              — {msg}
            </li>
          {/each}
        </ul>
      </div>
    {/if}

    <div class="flex items-center gap-2">
      <Button onclick={save} disabled={saving}>
        <Icon name={saving ? 'spinner' : 'save'} size={14} class="mr-1.5" />
        {saving ? t('settings.saving') : t('settings.rawSave')}
      </Button>
      <Button variant="outline" onclick={reload} disabled={saving || loading}>
        <Icon name="refreshCw" size={14} class="mr-1.5" />
        {t('settings.rawReload')}
      </Button>
    </div>
  {/if}
</div>
