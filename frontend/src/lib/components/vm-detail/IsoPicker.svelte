<script>
  import { t } from '$lib/i18n.svelte.js';
  import { filterSortIsos, formatIsoSize, formatIsoDate } from '$lib/utils/isoPicker.js';
  import { Icon } from '@lucide/svelte';

  let {
    isos = [],
    value = $bindable(''),
    allowEmpty = false,
    emptyLabel = '',
    maxHeight = '14rem',
  } = $props();

  let query = $state('');
  let sort = $state('name_asc');

  const visible = $derived(filterSortIsos(isos, { query, sort }));
</script>

<div class="flex flex-col gap-2 min-w-0">
  <div class="flex items-center gap-2">
    <div class="relative flex-1 min-w-0">
      <Icon
        name="search"
        size={14}
        class="absolute left-2.5 top-1/2 -translate-y-1/2 text-muted-foreground pointer-events-none"
      />
      <input
        type="text"
        bind:value={query}
        placeholder={t('vmDetail.isoSearchPlaceholder')}
        class="input !py-1.5 !text-xs w-full pl-8"
        data-testid="iso-search"
      />
    </div>
    <select
      bind:value={sort}
      class="input !py-1.5 !text-xs w-auto shrink-0"
      aria-label={t('vmDetail.isoSortLabel')}
    >
      <option value="name_asc">{t('vmDetail.isoSortNameAsc')}</option>
      <option value="name_desc">{t('vmDetail.isoSortNameDesc')}</option>
      <option value="date_desc">{t('vmDetail.isoSortDateDesc')}</option>
      <option value="date_asc">{t('vmDetail.isoSortDateAsc')}</option>
    </select>
  </div>

  <div
    class="rounded-xl border border-border bg-background/60 overflow-y-auto"
    style={`max-height:${maxHeight}`}
    role="listbox"
    data-testid="iso-list"
  >
    {#if allowEmpty}
      <button
        type="button"
        role="option"
        aria-selected={value === ''}
        onclick={() => (value = '')}
        class="w-full text-left px-3 py-2 text-sm flex items-center justify-between gap-2 border-b border-border/60 {value ===
        ''
          ? 'bg-accent/10 text-accent'
          : 'hover:bg-muted'}"
      >
        <span class="truncate">{emptyLabel || t('vmDetail.ejectNoIso')}</span>
      </button>
    {/if}
    {#each visible as iso (iso.path || iso.name)}
      <button
        type="button"
        role="option"
        aria-selected={value === (iso.path || '')}
        onclick={() => (value = iso.path || '')}
        class="w-full text-left px-3 py-2 flex items-center gap-3 border-b border-border/40 last:border-b-0 {value ===
        (iso.path || '')
          ? 'bg-accent/10 text-accent'
          : 'hover:bg-muted'}"
      >
        <Icon name="disc" size={14} class="shrink-0 text-muted-foreground" />
        <span class="min-w-0 flex-1">
          <span class="block text-sm truncate" title={iso.name}>{iso.name}</span>
          <span class="block text-[10px] text-muted-foreground font-mono truncate">
            {iso.external ? iso.dir || 'external' : iso.pool || '—'}
          </span>
        </span>
        <span class="shrink-0 text-[10px] font-mono text-muted-foreground text-right">
          <span class="block">{formatIsoSize(iso.size)}</span>
          {#if iso.modified}
            <span class="block">{formatIsoDate(iso.modified)}</span>
          {/if}
        </span>
      </button>
    {:else}
      <div class="px-3 py-6 text-center text-xs text-muted-foreground">
        {t('vmDetail.isoNoMatch')}
      </div>
    {/each}
  </div>
</div>
