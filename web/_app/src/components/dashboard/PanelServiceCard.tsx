import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Power, RotateCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { api } from '@/lib/api'
import type { SystemService } from '@/lib/types'
import { useToast } from '@/providers/ToastProvider'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge, describeError } from '@/components/ui/feedback'

export function PanelServiceCard() {
  const { t } = useTranslation()
  const { toast } = useToast()
  const queryClient = useQueryClient()

  const serviceQuery = useQuery({
    queryKey: ['system', 'service'],
    queryFn: () => api.get<SystemService>('/system/service'),
    retry: false,
    staleTime: 15_000,
    refetchInterval: 30_000,
  })

  const setAutostart = useMutation({
    mutationFn: (enabled: boolean) =>
      api.put<SystemService>('/system/service/autostart', { enabled }),
    onSuccess: (service) => {
      queryClient.setQueryData(['system', 'service'], service)
      toast({
        tone: 'success',
        title: service.autostart ? t('dashboard.system.autostartOn') : t('dashboard.system.autostartOff'),
        description: t('dashboard.system.autostartHelp'),
      })
    },
    onError: (error) =>
      toast({
        tone: 'error',
        title: t('dashboard.system.actionFailed'),
        description: describeError(error, t).message,
      }),
  })

  const restart = useMutation({
    mutationFn: () => api.post<{ restarting: boolean }>('/system/service/restart'),
    onSuccess: () => {
      toast({
        tone: 'success',
        title: t('dashboard.system.restartStarted'),
        description: t('dashboard.system.restartHelp'),
      })
    },
    onError: (error) =>
      toast({
        tone: 'error',
        title: t('dashboard.system.actionFailed'),
        description: describeError(error, t).message,
      }),
  })

  const service = serviceQuery.data
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle>{t('dashboard.system.serviceTitle')}</CardTitle>
          {service ? (
            <Badge tone={service.active ? 'ok' : 'danger'}>
              {service.active
                ? t('dashboard.system.serviceActive')
                : t('dashboard.system.serviceInactive')}
            </Badge>
          ) : null}
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-sm text-muted-foreground">
          {service?.reason ?? t('dashboard.system.serviceDescription')}
        </p>
        {serviceQuery.error ? (
          <p role="alert" className="text-sm text-danger">
            {describeError(serviceQuery.error, t).message}
          </p>
        ) : null}
        {service ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              disabled={!service.can_set_autostart || setAutostart.isPending}
              loading={setAutostart.isPending}
              onClick={() => setAutostart.mutate(!service.autostart)}
            >
              <Power className="size-4" aria-hidden="true" />
              {service.autostart
                ? t('dashboard.system.disableAutostart')
                : t('dashboard.system.enableAutostart')}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={!service.can_restart || restart.isPending}
              loading={restart.isPending}
              onClick={() => {
                if (window.confirm(t('dashboard.system.restartConfirm'))) restart.mutate()
              }}
            >
              <RotateCw className="size-4" aria-hidden="true" />
              {t('dashboard.system.restartPanel')}
            </Button>
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
