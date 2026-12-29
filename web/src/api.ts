const token = location.hash.slice(1)

export async function api<T = object>(
  action: string,
  body: object = {},
): Promise<T> {
  if (!token) throw new Error('缺少管理令牌，请从 Cover 重新打开管理页')
  const response = await fetch('/api', {
    method: 'POST',
    redirect: 'error',
    cache: 'no-store',
    headers: { 'Content-Type': 'application/json', 'X-Cover': token },
    body: JSON.stringify({ action, ...body }),
    signal: AbortSignal.timeout(action === 'installUpdate' ? 600000 : action === 'state' ? 8000 : 60000),
  })
  const data = await response.json()
  if (!response.ok || data?.error)
    throw new Error(data.error || `请求失败 (${response.status})`)
  return data
}
