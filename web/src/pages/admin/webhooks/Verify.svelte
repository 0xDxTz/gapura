<script lang="ts">
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import Copy from '$ui/Copy.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Code from '../templates/Code.svelte'

  /** The signing secret, shown once, and how a receiver uses it. See docs/events.md. */
  let { secret }: { secret: string } = $props()

  const SNIPPETS = {
    node: `import { createHmac, timingSafeEqual } from 'node:crypto'

// body: the raw request body, before any JSON parsing
function verify(secret, header, body) {
  const { t, v1 = '' } = Object.fromEntries(header.split(',').map((p) => p.split('=')))
  if (!(Math.abs(Date.now() / 1000 - t) < 300)) return false // too old: a replay
  const want = createHmac('sha256', secret).update(t + '.').update(body).digest()
  const got = Buffer.from(v1, 'hex')
  return got.length === want.length && timingSafeEqual(got, want)
}`,
    python: `import hashlib, hmac, time

# body: the raw request body, as bytes
def verify(secret: str, header: str, body: bytes) -> bool:
    parts = dict(p.split("=", 1) for p in header.split(","))
    if abs(time.time() - int(parts["t"])) > 300:
        return False  # too old: a replay
    want = hmac.new(secret.encode(), parts["t"].encode() + b"." + body, hashlib.sha256)
    return hmac.compare_digest(want.hexdigest(), parts["v1"])`,
  }
  let language = $state<keyof typeof SNIPPETS>('node')
</script>

<div>
  <p>{t('webhooks.secret.text')}</p>
  <Copy value={secret} block />
  <div class="bar">
    <h3>{t('webhooks.verify')}</h3>
    <Segmented
      label={t('webhooks.verify.language')}
      bind:value={language}
      options={[
        { value: 'node', label: 'Node.js' },
        { value: 'python', label: 'Python' },
      ]}
    />
  </div>
  <p>{t('webhooks.verify.text', { header: `X-${session.brand}-Signature` })}</p>
  <Code text={SNIPPETS[language]} />
</div>

<style>
  div {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-top: 8px;
  }
  h3 {
    font-weight: 650;
  }
  p {
    color: var(--ink-2);
  }
</style>
