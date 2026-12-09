<script lang="ts">
  import { onMount } from 'svelte';
  import { replace } from 'svelte-spa-router';
  import { live, date } from './state.svelte';
  import type { Meter } from './state.svelte';
  import Thresholds from './Thresholds.svelte';
  import ConsumptionPace from './ConsumptionPace.svelte';
  import {
    preferences,
    quotaViews,
    normaliseQuotaView,
  } from './preferences.svelte';
  let { params = {} }: { params?: { view?: string } } = $props();
  let views = $derived(
    quotaViews.filter(
      (view) => view !== 'thresholds' || !!live.data?.thresholds?.length,
    ),
  );
  let now = $state(Date.now());
  let view = $derived(
    views.includes(normaliseQuotaView(params.view))
      ? normaliseQuotaView(params.view)
      : 'bars',
  );
  onMount(() => {
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  function elapsed(m: Meter): number | null {
    // Unlike observed Pace geometry, reset timelines advance on the live clock.
    if (!m.duration || m.duration <= 0 || !m.reset) return null;
    return Math.max(
      0,
      Math.min(100, 100 * (1 - (m.reset * 1000 - now) / (m.duration * 60000))),
    );
  }
  $effect(() => {
    preferences.view = view;
    if (params.view === 'zone' || params.view === 'consumption-pace') {
      void replace('/quota/pace');
    }
  });
  function sector(used: number): string {
    const angle = (used / 100) * Math.PI * 2;
    return `M60 60 L60 14 A46 46 0 ${used > 50 ? 1 : 0} 1 ${60 + 46 * Math.sin(angle)} ${60 - 46 * Math.cos(angle)} Z`;
  }
</script>

{#snippet gauge(value: number, label: string)}
  <div
    class="gauge"
    role="meter"
    aria-label={label}
    aria-valuenow={value}
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div style:width={`${value}%`}></div>
  </div>
{/snippet}

<nav class="secondary" aria-label="Quota view">
  {#each views as item}<a
      href={'#/quota/' + item}
      class:active={view === item}
      aria-current={view === item ? 'page' : undefined}
      >{item === 'fuel' ? 'FUEL TANK' : item.toUpperCase()}</a
    >{/each}
</nav>
{#if live.data}
  {#if live.data.quotaError}<p class="notice">
      Quota refresh failed. Values below are the last successful observation.
    </p>{/if}
  {#if live.data.usageDiagnostic}<p
      class="notice usage-diagnostic"
      role="status"
    >
      Last usage accounting issue:
      {live.data.usageDiagnostic}
    </p>{/if}
  <p class="eyebrow">QUOTA // OBSERVED {date(live.data.quotaAt)}</p>
  {#if view === 'thresholds'}
    <Thresholds />
  {:else if view === 'resets'}
    <section class="panel">
      <h1>RESET INVENTORY // {live.data.creditCount} AVAILABLE</h1>
      <p>Read-only preview. Use the terminal to redeem a reset.</p>
      {#if !live.data.credits.length}<p>
          Expiry details unavailable. No listed expiry does not mean no expiry.
        </p>{/if}
      {#each live.data.credits as credit}<article class="credit">
          <h2>{credit.title || 'Quota reset'} // {credit.status}</h2>
          <p>
            {!credit.expiryKnown
              ? 'Expiry information unavailable'
              : credit.expires
                ? 'EXPIRES ' + date(credit.expires)
                : 'Does not expire'}
          </p>
        </article>{/each}
      <p class="muted">
        The backend may return only some credits. This list does not establish
        redemption order.
      </p>
    </section>
  {:else}
    <div
      class:radial={view === 'pie'}
      class:zone={view === 'pace'}
      class="quota-grid"
    >
      {#each live.data.meters as meter}
        {@const cycle = elapsed(meter)}
        {@const cyclePercent = cycle === null ? null : Math.round(cycle)}
        <section class="panel quota-card">
          <h2>{meter.name}</h2>
          {#if meter.spend}
            <p class="spend-amount">{meter.details}</p>
            {#if meter.spend.status}<p class="muted">
                {meter.spend.status}
              </p>{/if}
            {#if meter.spend.capped}
              {@render gauge(meter.used, 'Spend cap used (rounded)')}
            {/if}
            {#if meter.reset}<p class="muted">
                PERIOD ENDS // {date(meter.reset)}
              </p>{/if}
          {:else}
            <div class="spread" class:pie-stats={view === 'pie'}>
              {#if view === 'fuel'}<span>FREE {100 - meter.used}%</span><span
                  class="muted">USED {meter.used}%</span
                >{:else}<span>USED {meter.used}%</span><span class="muted"
                  >FREE {100 - meter.used}%</span
                >{/if}
            </div>
            <div
              class="meter-graphic"
              class:bar-graphic={view === 'bars' || view === 'fuel'}
            >
              {#if view === 'pie'}
                <div class="pie-graphic">
                  <div class="pie-wrap">
                    <svg
                      viewBox="0 0 120 120"
                      role="img"
                      aria-label={`${meter.used}% quota used; ${cyclePercent === null ? 'reset cycle unavailable' : `${cyclePercent}% of reset cycle elapsed`}`}
                    >
                      <circle class="pie-base" cx="60" cy="60" r="46" />
                      {#if meter.used >= 100}<circle
                          class="pie-fill"
                          cx="60"
                          cy="60"
                          r="46"
                        />{:else if meter.used > 0}<path
                          class="pie-fill"
                          d={sector(meter.used)}
                        />{/if}
                      {#if cycle !== null}
                        <circle
                          class="pie-cycle-track"
                          cx="60"
                          cy="60"
                          r="54"
                        />
                        {#if cycle > 0}
                          <circle
                            class="pie-cycle-elapsed"
                            cx="60"
                            cy="60"
                            r="54"
                            pathLength="100"
                            transform="rotate(-90 60 60)"
                            stroke-dasharray={`${cycle} 100`}
                          />
                        {/if}
                      {/if}
                    </svg>
                  </div>
                  <div class="pie-legend">
                    <span>PIE&nbsp; // {meter.used}% USED</span>
                    {#if cyclePercent !== null}<span>
                        RING // {cyclePercent}% ELAPSED
                      </span>{/if}
                  </div>
                </div>
              {:else if view === 'pace'}
                {#if cycle !== null}
                  <ConsumptionPace
                    used={meter.used}
                    elapsed={cycle}
                    trail={meter.trail || []}
                    plot={meter.plot}
                  />
                {:else}<p class="empty">
                    Cycle duration or reset date unavailable — position cannot
                    be plotted.
                  </p>{/if}
              {:else}
                {@render gauge(
                  view === 'fuel' ? 100 - meter.used : meter.used,
                  view === 'fuel' ? 'Fuel remaining' : 'Quota used',
                )}
                {#if view === 'fuel'}<div class="spread muted">
                    <span>EMPTY</span><span>FULL</span>
                  </div>{/if}
                {#if cycle !== null}<p class="eyebrow">
                    RESET CYCLE // {Math.floor(cycle)}% ELAPSED
                  </p>
                  <div class="gauge timeline">
                    <div
                      style:width={`${view === 'fuel' ? 100 - cycle : cycle}%`}
                    ></div>
                  </div>{/if}
              {/if}
            </div>
            <p class="muted">
              {#if view === 'pie'}
                {#if cyclePercent === null}
                  RESET CYCLE UNAVAILABLE ·
                {:else}<span class="pie-compact-cycle">
                    RING {cyclePercent}% ELAPSED ·
                  </span>{/if}
              {/if}
              RESETS // {date(meter.reset)}
            </p>
            {#if meter.details}<p>{meter.details}</p>{/if}
          {/if}
        </section>
      {/each}
    </div>
    {#if !live.data.meters.length}<p class="empty">
        No quota windows reported yet.
      </p>{/if}
  {/if}
  <p class="muted">
    All reported windows are shown. API-equivalent learning and quota status
    scoring remain in the terminal for this first preview.
  </p>
{/if}

<style>
  .spend-amount {
    overflow-wrap: anywhere;
  }
  .usage-diagnostic {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
