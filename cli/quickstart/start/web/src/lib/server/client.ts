import { createClient } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { TodoService } from '$lib/gen/todo/v1/todo_pb';

const transport = createConnectTransport({ baseUrl: 'http://localhost:8090' });

export const todoClient = createClient(TodoService, transport);
