<script lang="ts">
  import { onMount, tick } from 'svelte';
  import type { Component } from 'svelte';
  import Router, { router } from 'svelte-spa-router';
  import { connect, live } from './state.svelte';
  import Quota from './Quota.svelte';
  import Sessions from './Sessions.svelte';
  import Usage from './Usage.svelte';
  import Missing from './Missing.svelte';
  import BlockLogo from './BlockLogo.svelte';
  import Startup from './Startup.svelte';
  import { preferences, savePreferences, themeUI } from './preferences.svelte';

  const usagePath = /^\/usage(?:\/(daily|weekly|cumulative))?\/?$/;
  const routes = new Map<string | RegExp, Component>([
    ['/', Quota],
    ['/quota/:view?', Quota],
    ['/sessions/:id?', Sessions],
    [usagePath, Usage],
    ['*', Missing],
  ]);
  const tabPaths = {
    quota: /^(?:\/|\/quota(?:\/[^/]+)?\/?)$/,
    sessions: /^\/sessions(?:\/[^/]+)?\/?$/,
    usage: usagePath,
  };
  let theme = $state('hacker');
  let starting = $state(true);
  let themeControl: HTMLSelectElement | undefined = $state();
  $effect(() => {
    if (!themeUI.requests) return;
    void tick().then(() => {
      themeControl?.focus();
      themeControl?.scrollIntoView({ block: 'nearest' });
    });
  });
  let brand = $state<HTMLAnchorElement>();
  const themes = ['hacker', 'rust', 'blue-steel', 'ultraviolet', 'nightshade'];
  $effect(() => {
    savePreferences();
  });
  $effect(() => {
    if (!live.data) return;
    for (const [tab, pattern] of Object.entries(tabPaths)) {
      if (pattern.test(router.location))
        preferences.tab = tab as typeof preferences.tab;
    }
  });
  onMount(() => {
    try {
      const saved = localStorage.getItem('codexometer.web.theme');
      if (saved && themes.includes(saved)) theme = saved;
    } catch {
      /* Optional preference. */
    }
    return connect();
  });
  function changeTheme() {
    try {
      localStorage.setItem('codexometer.web.theme', theme);
    } catch {
      /* Optional preference. */
    }
  }
</script>

<div class="shell" data-theme={theme} data-starting={starting}>
  <header inert={starting}>
    <div>
      <a
        class="brand"
        href="#/quota/bars"
        aria-label="CODEXOMETER"
        bind:this={brand}><BlockLogo /></a
      >
      <p>Your quota. Your sessions. Your command centre.</p>
    </div>
    <div class="connection">
      <span class:lit={live.connected} class="lamp"></span>{live.connected
        ? 'CONNECTED'
        : 'OFFLINE'}<small
        >EXPERIMENTAL // {live.data?.control
          ? 'SESSION CONTROL'
          : 'READ ONLY'}</small
      >
    </div>
  </header>
  <nav aria-label="Main navigation" inert={starting}>
    {#each Object.entries(tabPaths) as [tab, pattern]}
      {@const current = pattern.test(router.location)}
      <a
        class:active={current}
        href={tab === 'quota' ? '#/quota/' + preferences.view : '#/' + tab}
        aria-current={current ? 'page' : undefined}>{tab.toUpperCase()}</a
      >
    {/each}
  </nav>
  <main id="content" inert={starting}>
    {#if live.error}<p class="notice" role="status">{live.error}</p>{/if}
    {#if live.data}<Router {routes} />{:else if !live.error}<p class="empty">
        Connecting to your local Codexometer…
      </p>{/if}
  </main>
  <footer inert={starting}>
    <span>v{live.data?.version || '…'} // LOCAL ONLY</span>
    <span
      >{live.data?.control
        ? 'Session control enabled. Stop the server to revoke access.'
        : 'No actions can be sent from this preview.'}</span
    >
    <label
      >THEME // <select
        aria-label="Theme"
        bind:this={themeControl}
        bind:value={theme}
        onchange={changeTheme}
        >{#each themes as name}<option value={name}
            >{name.replace('-', ' ').toUpperCase()}</option
          >{/each}</select
      ></label
    >
  </footer>
  {#if starting}<Startup
      target={brand}
      onfinish={() => (starting = false)}
    />{/if}
</div>
