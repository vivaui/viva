<script lang="ts">
  import { onMount } from 'svelte';
  import type { Demo, PreviewState, Theme } from '../lib/types';
  import { messages, type Locale } from '../lib/i18n';
  import { previewMeasurement, previewPath, previewTimeout, previewUpdate, previewWheel } from '../lib/preview';
  import { Button } from '$lib/components/ui/button';
  import Icon from './Icon.svelte';

  let { componentID, title, example, revision, locale, height, poster }: {
    componentID: string; title: string; example: Demo; revision: string; locale: Locale; height?: number;
    poster?: { light: string; dark: string; compact: Record<Theme, string>; alt: string; launch: string };
  } = $props();
  let measuredHeight = $state<number | null>(null);
  // A declared height is the stage floor: the example reserves room for the
  // content it can paint later (open menus and popups), so interacting with it
  // never resizes the documentation layout. Measurement can only grow the
  // stage when the declared height turns out to be too small.
  const canvasHeight = $derived(Math.max(measuredHeight ?? 0, height && height > 0 ? height : 0) || 260);
  const text = $derived(messages[locale]);
  let theme = $state<Theme>('light');
  // The story controls of an overview example, in the window's title bar.
  let previewSize = $state('medium');
  let previewDisabled = $state(false);
  let previewLoading = $state(false);
  let mounted = $state(false);
  let activated = $state(false);
  let resetVersion = $state(0);
  let loadState = $state<PreviewState>('loading');
  let message = $state('');
  let container = $state<HTMLDivElement>();
  let frameMount = $state<HTMLDivElement>();
  let sizeMenu = $state<HTMLDetailsElement>();
  let activeFrame: HTMLIFrameElement | null = null;
  let timeout: ReturnType<typeof setTimeout> | undefined;
  // Only a story that applies the knobs gets the controls; another overview
  // would show switches that change nothing.
  const knobs = $derived(componentID === 'button' && example.ID === 'overview');
  const path = $derived(previewPath(componentID, example.ID, theme, revision, locale, knobs
    ? { size: previewSize, disabled: previewDisabled, loading: previewLoading }
    : null));

  onMount(() => {
    theme = document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
    mounted = true;
    const observer = poster ? null : new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) {
        activated = true;
        observer?.disconnect();
      }
    }, { rootMargin: '200px' });
    if (container) observer?.observe(container);
    const receiveTheme = (event: Event) => {
      const next = (event as CustomEvent<{ theme: Theme }>).detail?.theme;
      if (next === 'dark' || next === 'light') theme = next;
    };
    const receiveMessage = (event: MessageEvent) => {
      const measured = previewMeasurement(event, window.location.origin, activeFrame?.contentWindow ?? null);
      if (measured !== null) {
        measuredHeight = measured;
        return;
      }
      const wheel = previewWheel(event, window.location.origin, activeFrame?.contentWindow ?? null);
      if (wheel) {
        window.scrollBy(wheel.deltaX, wheel.deltaY);
        return;
      }
      const update = previewUpdate(event, window.location.origin, activeFrame?.contentWindow ?? null, loadState);
      if (!update) return;
      clearTimeout(timeout);
      loadState = update.state;
      message = update.message;
    };
    window.addEventListener('viva-theme-change', receiveTheme);
    window.addEventListener('message', receiveMessage);
    const closeMenus = (event: MouseEvent) => {
      for (const menu of document.querySelectorAll<HTMLDetailsElement>('details.preview-menu, details.preview-size-menu')) {
        if (menu.open && !menu.contains(event.target as Node)) menu.open = false;
      }
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      for (const menu of document.querySelectorAll<HTMLDetailsElement>('details.preview-menu, details.preview-size-menu')) menu.open = false;
    };
    document.addEventListener('click', closeMenus);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      observer?.disconnect();
      window.removeEventListener('viva-theme-change', receiveTheme);
      window.removeEventListener('message', receiveMessage);
      document.removeEventListener('click', closeMenus);
      document.removeEventListener('keydown', closeOnEscape);
      clearTimeout(timeout);
    };
  });

  $effect(() => {
    const source = path;
    resetVersion;
    if (!mounted || !activated || !frameMount) return;
    clearTimeout(timeout);
    loadState = 'loading';
    measuredHeight = null;
    message = '';
    const frame = document.createElement('iframe');
    frame.title = `${title}: ${example.Title} — Go WebAssembly`;
    frame.src = source;
    frame.className = 'preview-frame';
    frame.referrerPolicy = 'same-origin';
    activeFrame = frame;
    frameMount.replaceChildren(frame);
    timeout = setTimeout(() => {
      if (activeFrame !== frame) return;
      loadState = 'error';
      message = '';
    }, previewTimeout);
    return () => {
      clearTimeout(timeout);
      if (activeFrame === frame) activeFrame = null;
      frame.remove();
    };
  });

  const sizeName = (value: string) => ({ xsmall: 'XSmall', small: 'Small', medium: 'Medium', large: 'Large' } as Record<string, string>)[value] ?? value;

  function runFromPoster(event: MouseEvent) {
    if (activated || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    activated = true;
  }

  function reset() {
    activated = true;
    resetVersion += 1;
    previewSize = 'medium';
    previewDisabled = false;
    previewLoading = false;
  }

</script>

<div class="example-demo" bind:this={container}>
  <div class="example-toolbar">
    {#if !poster}
      <div class="window-dots" aria-hidden="true"><span class="window-dot window-dot-close"></span><span class="window-dot window-dot-min"></span><span class="window-dot window-dot-max"></span></div>
    {/if}
    <span class="window-title">{poster || example.ID === 'overview' ? title : example.Title}</span>
    <div class="window-actions">
      {#if knobs}
        <div class="preview-options">
          <details class="preview-size-menu" bind:this={sizeMenu}>
            <summary aria-label={text.previewSize}>{text.previewSize}: {sizeName(previewSize)}</summary>
            <div class="preview-menu-body">
              {#each [['xsmall', 'XSmall'], ['small', 'Small'], ['medium', 'Medium'], ['large', 'Large']] as [value, label]}
                <button type="button" aria-current={previewSize === value ? 'true' : undefined} onclick={() => { previewSize = value; if (sizeMenu) sizeMenu.open = false; }}>
                  <span class="preview-check">{#if previewSize === value}<Icon name="check" size={12} />{/if}</span>{label}
                </button>
              {/each}
            </div>
          </details>
          <details class="preview-menu">
            <summary>{text.previewOptions}</summary>
            <div class="preview-menu-body">
              <label><input type="checkbox" bind:checked={previewDisabled} /> {text.previewDisabled}</label>
              <label><input type="checkbox" bind:checked={previewLoading} /> {text.previewLoading}</label>
            </div>
          </details>
        </div>
      {/if}
      {#if !poster || activated}
        <button type="button" class="window-action" onclick={reset} disabled={!mounted} aria-label={`${text.resetExample}: ${example.Title}`} title={text.reset}><Icon name="reset" size={14} /></button>
      {/if}
      {#if poster}
        <a class="preview-launch" href={path} target="_blank" rel="noopener noreferrer" onclick={runFromPoster}>{activated ? text.openPreview : poster.launch}</a>
      {:else}
        <a class="window-action" href={path} target="_blank" rel="noopener noreferrer" aria-label={`${text.openPreview}: ${example.Title}`} title={text.openPreview}><Icon name="arrow" size={14} /></a>
      {/if}
    </div>
  </div>
  <div class="preview-canvas" style={`height:${canvasHeight}px`} data-state={loadState} aria-label={`${example.Title} ${text.preview}`} aria-busy={mounted && activated && loadState === 'loading'}>
    <div class="preview-mount" bind:this={frameMount}></div>
    {#if poster && !activated}
      <picture class="preview-poster">
        <source media="(max-width: 550px)" srcset={poster.compact[theme]} width="300" height="270" />
        <img src={poster[theme]} alt={poster.alt} width="490" height="270" />
      </picture>
    {:else if loadState === 'loading'}
      <div class="preview-overlay"><p>{!mounted ? text.noJS : activated ? text.starting : text.waiting}</p></div>
    {:else if loadState === 'error'}
      <div class="preview-overlay preview-error"><Icon name="warning" size={24} /><strong>{text.unavailable}</strong><p>{message ? `${text.runtimeError} ${message}` : text.timeout}</p><Button variant="outline" onclick={reset}>{text.retry}</Button></div>
    {/if}
  </div>
</div>
