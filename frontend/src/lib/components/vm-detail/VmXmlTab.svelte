<script>
  /**
   * VmXmlTab — raw domain XML viewer/editor (admin only, the tab itself is
   * only registered for admins in VmDetail.svelte).
   *
   * Shows the persistent (inactive) libvirt definition. "Edit" switches to
   * a textarea; Save redefines the domain from the edited XML. Every
   * validation error is surfaced verbatim from libvirt so the operator
   * sees immediately what is wrong — that is the whole point of the tab.
   * Ownership, volumes.json and pool metadata are untouched: this is a
   * redefine of the same domain, never an import.
   */
  import { api, auth } from '$lib/stores/auth.svelte.js';
  import { t } from '$lib/i18n.svelte.js';
  import { toast } from '$lib/components/ui/toast';
  import { Button } from '$lib/components/ui/button';
  import Icon from '$lib/components/Icon.svelte';

  let { vmId } = $props();

  let xml = $state('');
  let edited = $state('');
  let loading = $state(true);
  let saving = $state(false);
  let editMode = $state(false);
  let saveError = $state('');
  let copied = $state(false);

  async function load() {
    loading = true;
    saveError = '';
    try {
      const r = await api.getVMXml(vmId);
      xml = r.xml || '';
      if (editMode) edited = xml;
    } catch (err) {
      xml = '';
      toast.error(err.message);
    } finally {
      loading = false;
    }
  }

  function startEdit() {
    edited = xml;
    editMode = true;
    saveError = '';
  }

  function cancelEdit() {
    editMode = false;
    saveError = '';
  }

  async function save() {
    saving = true;
    saveError = '';
    try {
      await api.setVMXml(vmId, edited);
      editMode = false;
      toast.success(t('vmDetail.xmlSaved'));
      await load();
    } catch (err) {
      // 400 bodies carry libvirt's own error text — show it inline instead
      // of hiding it behind a toast.
      saveError = err.message;
    } finally {
      saving = false;
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(xml);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      toast.error(t('storage.copyFailed'));
    }
  }

  load();
</script>

<div class="space-y-3">
  {#if !editMode}
    <div class="flex items-center gap-2 flex-wrap">
      {#if auth.role === 'admin'}
        <Button size="sm" variant="outline" onclick={startEdit} disabled={loading}>
          <Icon name="pencil" size={13} class="mr-1.5" />
          {t('vmDetail.xmlEdit')}
        </Button>
      {/if}
      <Button size="sm" variant="ghost" onclick={copy} disabled={loading}>
        <Icon name={copied ? 'check' : 'copy'} size={13} class="mr-1.5" />
        {copied ? t('common.copied') : t('vmDetail.xmlCopy')}
      </Button>
      <Button size="sm" variant="ghost" onclick={load} disabled={loading}>
        <Icon name="refreshCw" size={13} class="mr-1.5" />
        {t('vmDetail.xmlRefresh')}
      </Button>
      <span class="text-xs text-muted-foreground">{t('vmDetail.xmlEditHint')}</span>
    </div>

    {#if loading}
      <p class="text-sm text-muted-foreground">{t('common.loading')}</p>
    {:else if !xml}
      <p class="text-sm text-destructive">{saveError || t('common.error')}</p>
    {:else}
      <pre
        class="p-3 rounded-md bg-muted/30 border border-border text-xs font-mono leading-relaxed overflow-auto max-h-[32rem] text-foreground/90">{xml}</pre
      >
    {/if}
  {:else}
    <textarea
      class="w-full h-[32rem] p-3 rounded-md bg-muted/30 border border-border font-mono text-xs leading-relaxed text-foreground focus:outline-none focus:ring-1 focus:ring-accent resize-y"
      spellcheck="false"
      bind:value={edited}
      aria-label={t('vmDetail.xmlTab')}
    ></textarea>

    {#if saveError}
      <div class="rounded-md border border-destructive/40 bg-destructive/10 p-3">
        <p class="text-xs font-mono text-destructive break-all whitespace-pre-wrap">{saveError}</p>
      </div>
    {/if}

    <div class="flex items-center gap-2">
      <Button size="sm" onclick={save} disabled={saving}>
        <Icon name={saving ? 'spinner' : 'save'} size={13} class="mr-1.5" />
        {saving ? t('settings.saving') : t('vmDetail.xmlSave')}
      </Button>
      <Button size="sm" variant="outline" onclick={cancelEdit} disabled={saving}>
        {t('vmDetail.xmlCancel')}
      </Button>
    </div>
  {/if}
</div>
