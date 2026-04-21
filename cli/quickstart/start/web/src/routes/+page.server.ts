import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import { todoClient } from '$lib/server/client';
import { Priority, Status } from '$lib/gen/todo/v1/todo_pb';
import {
	CreateTodoRequestSchema,
	ToggleTodoRequestSchema,
	DeleteTodoRequestSchema,
	UpdateTodoRequestSchema,
	SetRatingRequestSchema,
	AddCommentRequestSchema,
	AddLabelRequestSchema,
	SetProgressRequestSchema,
	LabelSchema
} from '$lib/gen/todo/v1/todo_pb';
import { validate } from '$lib/validate';

export const load: PageServerLoad = async () => {
	const { todos, total } = await todoClient.listTodos({});
	return { todos, total };
};

export const actions: Actions = {
	create: async ({ request }) => {
		const data = await request.formData();
		const v = validate(CreateTodoRequestSchema, {
			title: String(data.get('title') ?? '').trim(),
			description: String(data.get('description') ?? '').trim() || undefined,
			priority: parsePriority(String(data.get('priority') ?? '')),
			assignee: String(data.get('assignee') ?? '').trim() || undefined
		});
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.createTodo(v.value);
	},

	toggle: async ({ request }) => {
		const data = await request.formData();
		const v = validate(ToggleTodoRequestSchema, { id: String(data.get('id')) });
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.toggleTodo(v.value);
	},

	delete: async ({ request }) => {
		const data = await request.formData();
		const v = validate(DeleteTodoRequestSchema, { id: String(data.get('id')) });
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.deleteTodo(v.value);
	},

	updateStatus: async ({ request }) => {
		const data = await request.formData();
		const v = validate(UpdateTodoRequestSchema, {
			id: String(data.get('id')),
			status: parseStatus(String(data.get('status') ?? ''))
		});
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.updateTodo(v.value);
	},

	setRating: async ({ request }) => {
		const data = await request.formData();
		const v = validate(SetRatingRequestSchema, {
			todoId: String(data.get('todoId')),
			rating: parseInt(String(data.get('rating') ?? '1'), 10)
		});
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.setRating(v.value);
	},

	addComment: async ({ request }) => {
		const data = await request.formData();
		const ratingRaw = parseInt(String(data.get('rating') ?? '0'), 10);
		const v = validate(AddCommentRequestSchema, {
			todoId: String(data.get('todoId')),
			author: String(data.get('author') ?? '').trim() || 'Anonymous',
			body: String(data.get('body') ?? '').trim(),
			rating: ratingRaw || undefined
		});
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.addComment(v.value);
	},

	addLabel: async ({ request }) => {
		const data = await request.formData();
		const labelV = validate(LabelSchema, {
			name: String(data.get('name') ?? '').trim(),
			color: String(data.get('color') ?? '') || undefined
		});
		if (!labelV.ok) return fail(400, { error: labelV.error });
		const v = validate(AddLabelRequestSchema, {
			todoId: String(data.get('todoId')),
			label: labelV.value
		});
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.addLabel(v.value);
	},

	setProgress: async ({ request }) => {
		const data = await request.formData();
		const todoId = String(data.get('todoId'));
		const kind = String(data.get('kind'));
		const progress =
			kind === 'percent'
				? { case: 'percentComplete' as const, value: parseInt(String(data.get('value') ?? '0'), 10) }
				: { case: 'completionNote' as const, value: String(data.get('value') ?? '') };
		const v = validate(SetProgressRequestSchema, { todoId, progress });
		if (!v.ok) return fail(400, { error: v.error });
		await todoClient.setProgress(v.value);
	}
};

function parsePriority(v: string): Priority {
	const map: Record<string, Priority> = {
		low: Priority.LOW,
		medium: Priority.MEDIUM,
		high: Priority.HIGH,
		critical: Priority.CRITICAL
	};
	return map[v.toLowerCase()] ?? Priority.MEDIUM;
}

function parseStatus(v: string): Status {
	const map: Record<string, Status> = {
		pending: Status.PENDING,
		in_progress: Status.IN_PROGRESS,
		blocked: Status.BLOCKED,
		done: Status.DONE,
		cancelled: Status.CANCELLED
	};
	return map[v.toLowerCase()] ?? Status.UNSPECIFIED;
}
