<script lang="ts">
  import { api } from '../lib/api'
  import Card from '../lib/ui/Card.svelte'
  import Button from '../lib/ui/Button.svelte'
  import Input from '../lib/ui/Input.svelte'
  import Notice from '../lib/ui/Notice.svelte'
  import { panel } from '../lib/motion'

  let { onsuccess, oidc, passwordEnabled }: {
    onsuccess: () => void
    oidc: boolean
    passwordEnabled: boolean
  } = $props()
  let username = $state('')
  let password = $state('')
  let error = $state('')
  let busy = $state(false)

  async function submit() {
    busy = true
    error = ''
    try {
      await api.login(username, password)
      onsuccess()
    } catch (e: any) {
      error = e.status === 401 ? 'Wrong username or password.' : e.message
      password = ''
    } finally {
      busy = false
    }
  }
</script>

<div class="login">
  <Card title="Sign in">
    {#if oidc}
      <form class="sso" method="get" action="/api/v1/auth/oidc/login">
        <Button type="submit">Sign in with OpenID Connect</Button>
      </form>
    {/if}
    {#if passwordEnabled}
      <p class="secondary lead">This Boop server is protected. Use the username and password from its environment.</p>
      <form
        onsubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <Input bind:value={username} placeholder="Username" aria-label="Username" autocomplete="username" required />
        <Input bind:value={password} placeholder="Password" aria-label="Password" type="password" autocomplete="current-password" required />
        {#if error}<div transition:panel><Notice tone="bad">{error}</Notice></div>{/if}
        <Button type="submit" disabled={busy || !username || !password}>{busy ? 'Signing in' : 'Sign in'}</Button>
      </form>
    {/if}
  </Card>
</div>

<style>
  .login { max-width: 380px; margin: var(--up-space-7) auto 0; }
  .sso { margin-bottom: var(--up-space-3); }
  .lead { font: var(--up-type-meta); line-height: 1.6; margin-bottom: 12px; }
  form { display: flex; flex-direction: column; gap: var(--up-space-3); }
</style>
