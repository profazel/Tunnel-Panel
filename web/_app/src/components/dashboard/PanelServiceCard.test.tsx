import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'

import type { SystemService } from '@/lib/types'
import { ToastProvider } from '@/providers/ToastProvider'

vi.mock('@/lib/api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/api')>('@/lib/api')
  return {
    ...actual,
    api: { get: vi.fn(), post: vi.fn(), put: vi.fn() },
  }
})

const { api } = await import('@/lib/api')
const { PanelServiceCard } = await import('./PanelServiceCard')

function service(overrides: Partial<SystemService> = {}): SystemService {
  return {
    installed: true,
    active: true,
    active_state: 'active',
    autostart: true,
    unit_file_state: 'enabled',
    can_restart: true,
    can_set_autostart: true,
    ...overrides,
  }
}

function mount(children: ReactNode = <PanelServiceCard />) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <ToastProvider>{children}</ToastProvider>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  vi.mocked(api.get).mockResolvedValue(service() as never)
  vi.mocked(api.put).mockResolvedValue(service({ autostart: false, unit_file_state: 'disabled' }) as never)
  vi.mocked(api.post).mockResolvedValue({ restarting: true } as never)
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('PanelServiceCard', () => {
  it('disables boot autostart without stopping the running service', async () => {
    mount()
    fireEvent.click(await screen.findByRole('button', { name: /start at boot: off/i }))

    await waitFor(() =>
      expect(api.put).toHaveBeenCalledWith('/system/service/autostart', { enabled: false }),
    )
    expect(await screen.findByText(/panel will not start automatically at boot/i)).toBeTruthy()
  })

  it('confirms and requests a graceful panel service restart', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    mount()
    fireEvent.click(await screen.findByRole('button', { name: /restart panel/i }))

    expect(confirm).toHaveBeenCalledOnce()
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('/system/service/restart'))
  })

  it('does not offer actions when this instance is not managed by systemd', async () => {
    vi.mocked(api.get).mockResolvedValue(
      service({
        installed: false,
        can_restart: false,
        can_set_autostart: false,
        reason: 'Panel service controls require a systemd-managed installation.',
      }) as never,
    )
    mount()

    expect(await screen.findByRole('button', { name: /start at boot: off/i })).toHaveProperty(
      'disabled',
      true,
    )
    expect(screen.getByRole('button', { name: /restart panel/i })).toHaveProperty('disabled', true)
  })
})
