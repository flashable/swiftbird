// Cloudflare Pages Function: 官网只读展示接口边缘代理
// 仅放行官网展示所需的 4 个只读 GET 接口，不透传任何注册、登录、充值或管理接口。

interface PagesFunctionContext {
  request: Request;
  env: {
    CONTROL_PLANE_ORIGIN?: string;
  };
}

const DEFAULT_ORIGIN = 'http://43-131-56-208.sslip.io:8088';

const ALLOWED_SHOWCASE_PATHS = new Set([
  '/api/v1/plans',
  '/api/v1/releases/latest',
  '/api/v1/announcements',
  '/api/v1/bootstrap',
]);

export async function onRequest(context: PagesFunctionContext): Promise<Response> {
  const { request, env } = context;
  const incomingUrl = new URL(request.url);

  if (request.method !== 'GET' && request.method !== 'HEAD') {
    return new Response(JSON.stringify({ error: 'method not allowed on showcase portal' }), {
      status: 405,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  if (!ALLOWED_SHOWCASE_PATHS.has(incomingUrl.pathname)) {
    return new Response(JSON.stringify({ error: 'not found' }), {
      status: 404,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  const originBase = (env.CONTROL_PLANE_ORIGIN || DEFAULT_ORIGIN).replace(/\/+$/, '');
  const targetUrl = `${originBase}${incomingUrl.pathname}${incomingUrl.search}`;

  const upstream = await fetch(targetUrl, {
    method: request.method,
    headers: {
      Accept: 'application/json',
      'X-Forwarded-Proto': 'https',
      'X-Forwarded-Host': incomingUrl.host,
    },
    redirect: 'manual',
  });

  const respHeaders = new Headers(upstream.headers);
  respHeaders.set('Cache-Control', 'public, max-age=30');
  respHeaders.delete('set-cookie');

  return new Response(upstream.body, {
    status: upstream.status,
    statusText: upstream.statusText,
    headers: respHeaders,
  });
}
