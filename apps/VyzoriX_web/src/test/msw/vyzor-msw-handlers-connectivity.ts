import { http, HttpResponse } from 'msw';

const HealthEndpoint = '/health';

export function createConnectivityHandlers() {
  return [

    http.get(HealthEndpoint, () => HttpResponse.json({ status: 'ok' })),
  ];
}
