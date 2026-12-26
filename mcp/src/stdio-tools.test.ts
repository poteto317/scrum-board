import { createServer, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import { execFile } from 'node:child_process';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { Client } from '@modelcontextprotocol/sdk/client/index.js';
import { StdioClientTransport } from '@modelcontextprotocol/sdk/client/stdio.js';

const execFileAsync = promisify(execFile);
const mcpSrcDir = dirname(fileURLToPath(import.meta.url)); // mcp/src
const mcpRoot = join(mcpSrcDir, '..'); // mcp/
const distIndex = join(mcpRoot, 'dist', 'index.js');

const EXPECTED_TOOLS = [
  'create_item',
  'get_board',
  'get_item',
  'list_projects',
  'set_active_project',
  'update_assignee',
  'update_item',
  'update_status',
].sort();

const mockItem = {
  number: 8,
  id: 42,
  title: 'stdio fixture',
  status: 'Todo',
};

type RecordedRequest = { method: string; url: string; body: string };

function pathOnly(url: string): string {
  return url.split('?')[0] ?? url;
}

describe('MCP stdio tool registration and calls', () => {
  let server: Server;
  let mockOrigin = '';
  let patchStatus = 200;
  let recorded: RecordedRequest[] = [];
  let client: Client;
  let transport: StdioClientTransport;

  beforeAll(async () => {
    server = createServer(async (req: IncomingMessage, res: ServerResponse) => {
      const chunks: Buffer[] = [];
      for await (const chunk of req) {
        chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
      }
      const body = Buffer.concat(chunks).toString('utf8');
      const url = req.url ?? '';
      const method = req.method ?? 'GET';
      recorded.push({ method, url, body });

      const json = (status: number, data: unknown) => {
        res.writeHead(status, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify(data));
      };

      if (method === 'GET' && pathOnly(url) === '/api/items/by-number/8') {
        json(200, mockItem);
        return;
      }
      if (method === 'PATCH' && pathOnly(url) === '/api/items/by-number/8/status') {
        if (patchStatus >= 200 && patchStatus < 300) {
          json(patchStatus, { ...mockItem, status: 'Doing' });
        } else {
          json(patchStatus, { message: 'fail' });
        }
        return;
      }
      if (method === 'GET' && pathOnly(url) === '/api/board') {
        json(200, { items: [] });
        return;
      }
      json(404, { message: 'not found' });
    });

    await new Promise<void>((resolve) => {
      server.listen(0, '127.0.0.1', () => resolve());
    });
    const addr = server.address();
    if (!addr || typeof addr === 'string') {
      throw new Error('expected TCP address');
    }
    mockOrigin = `http://127.0.0.1:${addr.port}`;

    await execFileAsync('npm', ['run', 'build'], { cwd: mcpRoot });

    transport = new StdioClientTransport({
      command: process.execPath,
      args: [distIndex],
      env: { SCRUM_BOARD_BASE_URL: mockOrigin },
      cwd: mcpRoot,
      stderr: 'ignore',
    });
    client = new Client({ name: 'stdio-tools-test', version: '0.0.0' });
    await client.connect(transport);
  }, 60_000);

  beforeEach(() => {
    patchStatus = 200;
    recorded = [];
  });

  afterAll(async () => {
    await client?.close().catch(() => undefined);
    await transport?.close().catch(() => undefined);
    await new Promise<void>((resolve, reject) => {
      server.close((err) => (err ? reject(err) : resolve()));
    });
  });

  it('lists exactly eight tools with expected inputSchema required fields', async () => {
    const listed = await client.listTools();
    const names = listed.tools.map((t) => t.name).sort();
    expect(names).toEqual(EXPECTED_TOOLS);

    const getItem = listed.tools.find((t) => t.name === 'get_item');
    const updateStatus = listed.tools.find((t) => t.name === 'update_status');
    expect(getItem?.inputSchema?.required).toEqual(expect.arrayContaining(['number']));
    expect(updateStatus?.inputSchema?.required).toEqual(
      expect.arrayContaining(['number', 'status']),
    );
  });

  it('get_item success reaches mock GET and returns JSON text', async () => {
    const result = await client.callTool({ name: 'get_item', arguments: { number: 8 } });
    expect(result.isError).toBeUndefined();
    expect(result.content[0]).toMatchObject({ type: 'text', text: JSON.stringify(mockItem) });
    expect(recorded.some((r) => r.method === 'GET' && pathOnly(r.url) === '/api/items/by-number/8')).toBe(
      true,
    );
  });

  it('get_board passes a projectId on, and refuses one that is not a positive integer', async () => {
    const call = (args: Record<string, unknown>) => client.callTool({ name: 'get_board', arguments: args });
    expect((await call({ projectId: 7 })).isError).toBeUndefined();
    expect((await call({})).isError).toBeUndefined();
    expect((await call({ projectId: 0 })).isError).toBe(true);
    expect(recorded.map((r) => r.url)).toEqual(['/api/board?projectId=7', '/api/board']);
  });

  it('update_status success reaches mock PATCH with body', async () => {
    const result = await client.callTool({
      name: 'update_status',
      arguments: { number: 8, status: 'Doing' },
    });
    expect(result.isError).toBeUndefined();
    const hit = recorded.find(
      (r) => r.method === 'PATCH' && pathOnly(r.url) === '/api/items/by-number/8/status',
    );
    expect(hit).toBeTruthy();
    expect(JSON.parse(hit!.body)).toEqual({ status: 'Doing' });
  });

  it('update_status offers only the four agents and refuses other names', async () => {
    const tool = (await client.listTools()).tools.find((t) => t.name === 'update_status');
    expect(tool?.inputSchema?.properties?.assignee).toMatchObject({
      enum: ['Cursor', 'Claude', 'Codex', 'Antigravity'],
    });
    expect(tool?.inputSchema?.required).not.toContain('assignee');
    const sent = recorded.length;
    const refused = await client
      .callTool({ name: 'update_status', arguments: { number: 8, status: 'Doing', assignee: 'Taro' } })
      .then((r) => r.isError === true, () => true);
    expect(refused).toBe(true);
    expect(recorded.length).toBe(sent);
  });

  it('update_status API error returns isError with HTTP 500', async () => {
    patchStatus = 500;
    const result = await client.callTool({
      name: 'update_status',
      arguments: { number: 8, status: 'Doing' },
    });
    expect(result.isError).toBe(true);
    expect(result.content[0]).toMatchObject({ type: 'text' });
    const text = (result.content[0] as { text: string }).text;
    expect(text).toContain('HTTP 500');
    expect(text).not.toContain('internal_error');
  });
});
