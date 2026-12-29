// Starts the gateway of infra/edge in Docker and makes links as the platform does.
import { execFileSync } from 'node:child_process';
import { createHmac } from 'node:crypto';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { setTimeout as sleep } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

export const image = 'nginxinc/nginx-unprivileged:1.29-alpine';
export const key = 'only for the tests of the gateway';
export const folder = fileURLToPath(new URL('../../infra/edge', import.meta.url));
export const docker = (...args: string[]) =>
  execFileSync('docker', args, { stdio: ['ignore', 'pipe', 'pipe'] }).toString().trim();

export const now = () => Math.floor(Date.now() / 1000);

/** A link as the platform makes it; the storage has its own parameters. */
export function link(path: string, life = 3600, secret = key): string {
  const expires = now() + life;
  const signature = createHmac('sha256', secret).update(`${path}\n${expires}`).digest('base64url');
  return `${path}?X-Amz-Signature=${crypto.randomUUID()}&edge-expires=${expires}&edge-signature=${signature}`;
}

/** The gateway cannot check the signature of the storage, so any one will do. */
export function uploadLink(path: string, age = 0): string {
  const date = new Date(Date.now() - age * 1000).toISOString().replace(/[-:]|\.\d+/g, '');
  const query = new URLSearchParams({
    'X-Amz-Algorithm': 'AWS4-HMAC-SHA256',
    'X-Amz-Credential': 'lumen/20270101/us-east-1/s3/aws4_request',
    'X-Amz-Date': date,
    'X-Amz-Expires': '3600',
    'X-Amz-SignedHeaders': 'content-length;content-type;host',
    'X-Amz-Signature': 'a'.repeat(64),
  });
  return `${path}?${query}`;
}

const listen = (server: Server) =>
  new Promise<number>((done) =>
    server.listen(0, '127.0.0.1', () => done((server.address() as AddressInfo).port)),
  );

export const mounts = [
  ...['-v', `${folder}/nginx.conf:/etc/nginx/nginx.conf:ro`],
  ...['-v', `${folder}/edge.js:/etc/nginx/edge/edge.js:ro`],
  ...['-v', `${folder}/templates:/etc/nginx/templates:ro`],
];

/** Starts it in front of the given server, both on the network of this computer. */
export async function startGateway(home: Server, env: Record<string, string>, options: string[] = []) {
  // A firewall may stop a container on its way to the host, so both share the network.
  const free = createServer();
  const port = await listen(free);
  await new Promise((done) => free.close(done));
  const all = {
    EDGE_KEY: key,
    EDGE_HOSTS: '127.0.0.1',
    EDGE_SCHEME: 'http',
    EDGE_LISTEN: `127.0.0.1:${port}`,
    EDGE_LISTEN_IPV6: `[::1]:${port}`,
    HOME_UPSTREAM: `127.0.0.1:${await listen(home)}`,
    NGINX_ENTRYPOINT_LOCAL_RESOLVERS: '1',
    ...env,
  };
  const container = docker(
    ...['run', '-d', '--network', 'host', '--cap-drop', 'ALL'],
    ...Object.entries(all).flatMap(([name, value]) => ['-e', `${name}=${value}`]),
    ...[...mounts, ...options, image],
  );
  const edge = `http://127.0.0.1:${port}`;
  for (let i = 0; ; i++) {
    try {
      await fetch(edge);
      return { container, edge, port };
    } catch (error) {
      if (i > 50) throw new Error(execFileSync('sh', ['-c', `docker logs ${container} 2>&1`]).toString(), { cause: error });
      await sleep(100);
    }
  }
}
