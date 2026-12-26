const route = '/api/v1/operator/terminal'

// Even valid input is translated to a fixed action. No typed line goes on the wire.
export const commands = [
  ['id -u', 'identity'], ['pwd', 'location'], ['ls', 'list'],
  ['cd /samples', 'samples'], ['cd /', 'root'], ['cat /samples/note.txt', 'note'],
] as const

export class Denied extends Error {}

async function call(token: string, operation: string, input?: unknown) {
  const response = await fetch(route + operation, {
    method: 'POST', headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
    body: JSON.stringify(input), redirect: 'error', cache: 'no-store', keepalive: operation === '/close',
    signal: AbortSignal.timeout(5000),
  })
  if ([401, 403].includes(response.status)) throw new Denied()
  if (response.status !== (operation === '' || operation === '/run' ? 200 : 204)) throw new Error()
  return response
}

export async function connect(token: string) {
  const id = await (await call(token, '')).json()
  if (typeof id !== 'string' || !/^[A-Z2-7]{26,128}$/.test(id)) throw new Error()
  return {
    async run(action: typeof commands[number][1]) {
      const { output } = await (await call(token, '/run', { id, action })).json()
      if (typeof output !== 'string' || output.length > 512 || /[^\x20-\x7e\n]/.test(output)) throw new Error()
      return output
    },
    check: () => call(token, '/continue', id),
    close: () => call(token, '/close', id),
  }
}

export type Connection = Awaited<ReturnType<typeof connect>>
