<script lang="ts">
  import { onMount } from 'svelte';
  import type { Nav } from '../lib/types';
  import Icon from './Icon.svelte';
  import { Button } from '$lib/components/ui/button';
  import { messages, componentPath, componentGroups, type Locale } from '../lib/i18n';

  let { items, currentID, locale }: { items: Nav[]; currentID: string; locale: Locale } = $props();
  const text = $derived(messages[locale]);
  let open = $state(false);
  let mounted = $state(false);
  let toggle = $state<HTMLButtonElement | HTMLAnchorElement | null>(null);
  let navigation: HTMLElement;
  let panel: HTMLDivElement;
  const scrollKey = $derived(`viva-docs-sidebar-scroll:${locale}`);
  const current = $derived(items.find(item => item.ID === currentID));
  const groups = $derived(componentGroups(items, locale));

  onMount(() => {
    mounted = true;
    try {
      const saved = Number(sessionStorage.getItem(scrollKey));
      if (Number.isFinite(saved) && saved > 0) panel.scrollTop = saved;
    } catch {}
  });

  function rememberScroll() {
    try {
      sessionStorage.setItem(scrollKey, String(panel.scrollTop));
    } catch {}
  }

  function navigationKey(event: KeyboardEvent) {
    const links = [...navigation.querySelectorAll<HTMLAnchorElement>('a')];
    const current = links.indexOf(document.activeElement as HTMLAnchorElement);
    if (current < 0) return;
    let next = current;
    if (event.key === 'ArrowDown') next = Math.min(current + 1, links.length - 1);
    else if (event.key === 'ArrowUp') next = Math.max(current - 1, 0);
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = links.length - 1;
    else return;
    event.preventDefault();
    links[next]?.focus();
  }

  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.isComposing) return;
    if (open && matchMedia('(max-width: 800px)').matches) {
      open = false;
      toggle?.focus();
    }
  }
</script>

<div class="sidebar-shell component-sidebar" class:enhanced={mounted}>
  <Button variant="ghost" class="mobile-nav-toggle hidden max-[800px]:flex h-auto min-h-[54px] justify-between gap-3 px-0" bind:ref={toggle} onclick={() => { open = !open; }} onkeydown={escape} aria-expanded={open} aria-controls="sidebar-panel" disabled={!mounted}>
    <span>{text.browse}</span>
    <span class="mobile-nav-end">
      {#if current}<span class="mobile-nav-current">{current.Title}</span>{/if}
      <Icon name="chevron" />
    </span>
  </Button>
  <div class="sidebar-panel" id="sidebar-panel" class:open>
    <div class="sidebar-head">
      <div class="nav-heading"><span>{text.components}</span></div>
    </div>
    <div class="sidebar-scroll" bind:this={panel}>
      <nav id="component-navigation" aria-label={text.components} bind:this={navigation}>
        {#each groups as group (group.Category)}
          <div class="component-group">
            <p class="component-group-title">{group.Label}</p>
            <ul class="component-list">
              {#each group.Pages as item (item.ID)}
                <li><a href={componentPath(locale, item.ID)} class="nav-link" onclick={rememberScroll} onkeydown={(event) => { escape(event); navigationKey(event); }} aria-current={currentID === item.ID ? 'page' : undefined}><span class="nav-link-label">{item.Title}</span></a></li>
              {/each}
            </ul>
          </div>
        {/each}
      </nav>
    </div>
  </div>
</div>
