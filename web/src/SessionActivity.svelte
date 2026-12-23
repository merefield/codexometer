<script lang="ts">
  import type { ActivityLine } from './contracts.generated';

  let { line }: { line: ActivityLine } = $props();
  const separator = ' // ';
</script>

<div class="activity" role="status" aria-atomic="true">
  <span class="wave" aria-hidden="true"><i>●</i><i>●</i><i>●</i></span>
  <strong>{line.label}</strong>
  {#if line.steps}<b class="steps" aria-hidden="true">{separator}{line.steps}</b
    >{/if}
  {#if line.subject}<b class="subject">{separator}{line.subject}</b>{/if}
  {#if line.message}<span class="message">{separator}{line.message}</span>{/if}
  {#if line.extra}<b class="extra">{separator}{line.extra}</b>{/if}
</div>

<style>
  .activity {
    container-type: inline-size;
    display: flex;
    align-items: center;
    white-space: pre;
    overflow: hidden;
    color: var(--accent);
    font-size: 13px;
    line-height: 1.6;
  }
  .wave {
    margin-right: 1ch;
  }
  .wave,
  strong,
  .subject {
    flex: none;
  }
  i {
    display: inline-block;
    font-style: normal;
    animation: wave 1s ease-in-out infinite;
  }
  i:nth-child(2) {
    animation-delay: -0.25s;
  }
  i:nth-child(3) {
    animation-delay: -0.5s;
  }
  @keyframes wave {
    50% {
      transform: scale(0.4);
      opacity: 0.55;
    }
  }
  strong,
  .subject,
  .message {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  strong {
    max-width: calc(100% - 4ch);
  }
  .subject {
    max-width: 36%;
  }
  .message {
    color: var(--ink);
  }
  @container (width < 60ch) {
    .steps,
    .extra {
      display: none;
    }
  }
  @container (width < 42ch) {
    .subject {
      display: none;
    }
  }
</style>
