<script lang="ts">
	import { enhance } from '$app/forms';
	import type { PageData } from './$types';
	import { Priority, Status } from '$lib/gen/todo/v1/todo_pb';
	import type { Todo } from '$lib/gen/todo/v1/todo_pb';

	let { data }: { data: PageData } = $props();

	// Track which todo rows are expanded to show comments / actions
	let expanded = $state<Record<string, boolean>>({});
	let showAddComment = $state<Record<string, boolean>>({});
	let showAddLabel = $state<Record<string, boolean>>({});
	let showSetProgress = $state<Record<string, boolean>>({});

	function toggle(id: string) {
		expanded[id] = !expanded[id];
	}

	// ── Helpers ─────────────────────────────────────────────────────────────

	const PRIORITY_META: Record<
		Priority,
		{ label: string; class: string; dot: string }
	> = {
		[Priority.UNSPECIFIED]: { label: '—', class: 'bg-gray-100 text-gray-500', dot: 'bg-gray-400' },
		[Priority.LOW]: { label: 'Low', class: 'bg-blue-100 text-blue-700', dot: 'bg-blue-400' },
		[Priority.MEDIUM]: { label: 'Med', class: 'bg-yellow-100 text-yellow-700', dot: 'bg-yellow-400' },
		[Priority.HIGH]: { label: 'High', class: 'bg-orange-100 text-orange-700', dot: 'bg-orange-500' },
		[Priority.CRITICAL]: { label: 'Critical', class: 'bg-red-100 text-red-700', dot: 'bg-red-500' }
	};

	const STATUS_META: Record<Status, { label: string; class: string }> = {
		[Status.UNSPECIFIED]: { label: '—', class: 'text-gray-400' },
		[Status.PENDING]: { label: 'Pending', class: 'text-slate-500' },
		[Status.IN_PROGRESS]: { label: 'In Progress', class: 'text-blue-600' },
		[Status.BLOCKED]: { label: 'Blocked', class: 'text-red-500' },
		[Status.DONE]: { label: 'Done', class: 'text-green-600' },
		[Status.CANCELLED]: { label: 'Cancelled', class: 'text-gray-400 line-through' }
	};

	function stars(n: number) {
		return '★'.repeat(Math.max(0, Math.min(5, n))) + '☆'.repeat(5 - Math.max(0, Math.min(5, n)));
	}

	function fmtDate(ts: Todo['dueAt']) {
		if (!ts) return null;
		const d = new Date(Number(ts.seconds) * 1000);
		return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
	}

	function fmtTs(ts: Todo['createdAt']) {
		if (!ts) return '';
		const d = new Date(Number(ts.seconds) * 1000);
		return d.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
	}

	function progressLabel(todo: Todo): string | null {
		if (todo.progressDetail.case === 'percentComplete') {
			return `${todo.progressDetail.value}%`;
		}
		if (todo.progressDetail.case === 'completionNote') {
			return todo.progressDetail.value || null;
		}
		return null;
	}
</script>

<main class="mx-auto max-w-2xl px-4 py-8">
	<div class="mb-8 flex items-baseline justify-between">
		<h1 class="text-2xl font-bold tracking-tight">Todos</h1>
		<span class="text-sm text-gray-400">{data.total} total</span>
	</div>

	<!-- ── Create form ─────────────────────────────────────────────────────── -->
	<form method="POST" action="?/create" use:enhance class="mb-8 rounded-lg border bg-white p-4 shadow-sm">
		<h2 class="mb-3 text-sm font-semibold text-gray-600 uppercase tracking-wide">New Todo</h2>
		<div class="flex flex-col gap-2">
			<input
				name="title"
				placeholder="Title *"
				required
				class="rounded border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
			/>
			<input
				name="description"
				placeholder="Description (optional)"
				class="rounded border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
			/>
			<div class="flex gap-2">
				<select name="priority" class="flex-1 rounded border px-3 py-2 text-sm">
					<option value="low">Low priority</option>
					<option value="medium" selected>Medium priority</option>
					<option value="high">High priority</option>
					<option value="critical">Critical</option>
				</select>
				<input
					name="assignee"
					placeholder="Assignee"
					class="flex-1 rounded border px-3 py-2 text-sm"
				/>
			</div>
			<button
				type="submit"
				class="self-end rounded bg-blue-600 px-5 py-2 text-sm font-medium text-white hover:bg-blue-700"
			>
				Add Todo
			</button>
		</div>
	</form>

	<!-- ── Todo list ───────────────────────────────────────────────────────── -->
	<ul class="space-y-3">
		{#each data.todos as todo (todo.id)}
			{@const pm = PRIORITY_META[todo.priority] ?? PRIORITY_META[Priority.UNSPECIFIED]}
			{@const sm = STATUS_META[todo.status] ?? STATUS_META[Status.UNSPECIFIED]}
			{@const isExpanded = expanded[todo.id]}
			{@const due = fmtDate(todo.dueAt)}
			{@const prog = progressLabel(todo)}

			<li class="rounded-lg border bg-white shadow-sm" class:opacity-60={todo.done}>
				<!-- ── Main row ── -->
				<div class="flex items-start gap-3 px-4 py-3">
					<!-- Checkbox toggle -->
					<form method="POST" action="?/toggle" use:enhance class="mt-0.5 shrink-0">
						<input type="hidden" name="id" value={todo.id} />
						<button type="submit" aria-label={todo.done ? 'Mark incomplete' : 'Mark complete'}>
							<input
								type="checkbox"
								checked={todo.done}
								class="pointer-events-none h-4 w-4 cursor-pointer"
								tabindex="-1"
							/>
						</button>
					</form>

					<!-- Body -->
					<div class="min-w-0 flex-1">
						<div class="flex flex-wrap items-center gap-2">
							<!-- Priority badge -->
							<span class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium {pm.class}">
								<span class="h-1.5 w-1.5 rounded-full {pm.dot}"></span>
								{pm.label}
							</span>

							<!-- Status -->
							<span class="text-xs {sm.class}">{sm.label}</span>

							<!-- Title -->
							<span
								class="text-sm font-medium"
								class:line-through={todo.done}
								class:text-gray-400={todo.done}
							>
								{todo.title}
							</span>
						</div>

						{#if todo.description}
							<p class="mt-1 text-xs text-gray-500 truncate">{todo.description}</p>
						{/if}

						<!-- Labels -->
						{#if todo.labels.length > 0}
							<div class="mt-1.5 flex flex-wrap gap-1">
								{#each todo.labels as label}
									<span
										class="rounded-full px-2 py-0.5 text-xs font-medium text-white"
										style="background-color: {label.color};"
									>
										{label.name}
									</span>
								{/each}
							</div>
						{/if}

						<!-- Meta row -->
						<div class="mt-1.5 flex flex-wrap items-center gap-3 text-xs text-gray-400">
							{#if (todo.rating ?? 0) > 0}
								<span class="text-yellow-500" title="Rating">{stars(todo.rating ?? 0)}</span>
							{/if}
							{#if todo.assignee}
								<span>👤 {todo.assignee}</span>
							{/if}
							{#if due}
								<span class:text-red-500={!todo.done && new Date(Number(todo.dueAt?.seconds) * 1000) < new Date()}>
									📅 {due}
								</span>
							{/if}
							{#if todo.comments.length > 0}
								<span>💬 {todo.comments.length}</span>
							{/if}
							{#if prog}
								<span class="font-medium text-blue-500">⬛ {prog}</span>
							{/if}
							{#if Object.keys(todo.metadata).length > 0}
								<span title={JSON.stringify(todo.metadata)}>🏷 {Object.keys(todo.metadata).length} meta</span>
							{/if}
						</div>
					</div>

					<!-- Actions -->
					<div class="flex shrink-0 items-center gap-1">
						<button
							onclick={() => toggle(todo.id)}
							class="rounded px-2 py-1 text-xs text-gray-400 hover:bg-gray-100 hover:text-gray-600"
						>
							{isExpanded ? '▲' : '▼'}
						</button>
						<form method="POST" action="?/delete" use:enhance>
							<input type="hidden" name="id" value={todo.id} />
							<button type="submit" class="rounded px-2 py-1 text-xs text-red-300 hover:text-red-600">
								✕
							</button>
						</form>
					</div>
				</div>

				<!-- ── Expanded panel ── -->
				{#if isExpanded}
					<div class="border-t bg-gray-50 px-4 py-3 space-y-4 rounded-b-lg">

						<!-- Progress bar (if percent) -->
						{#if todo.progressDetail.case === 'percentComplete'}
							<div>
								<div class="mb-1 flex justify-between text-xs text-gray-500">
									<span>Progress</span>
									<span>{todo.progressDetail.value}%</span>
								</div>
								<div class="h-1.5 w-full rounded-full bg-gray-200">
									<div
										class="h-1.5 rounded-full bg-blue-500 transition-all"
										style="width: {todo.progressDetail.value}%"
									></div>
								</div>
							</div>
						{/if}

						<!-- Metadata map -->
						{#if Object.keys(todo.metadata).length > 0}
							<div>
								<p class="mb-1 text-xs font-semibold text-gray-500 uppercase">Metadata</p>
								<div class="flex flex-wrap gap-1">
									{#each Object.entries(todo.metadata) as [k, v]}
										<span class="rounded bg-white border px-2 py-0.5 text-xs">
											<span class="font-medium text-gray-600">{k}</span>
											<span class="text-gray-400">:</span>
											<span class="text-gray-700">{v}</span>
										</span>
									{/each}
								</div>
							</div>
						{/if}

						<!-- Status update -->
						<form method="POST" action="?/updateStatus" use:enhance class="flex items-center gap-2">
							<input type="hidden" name="id" value={todo.id} />
							<span class="text-xs text-gray-500 shrink-0">Status:</span>
							<select name="status" class="rounded border px-2 py-1 text-xs">
								<option value="pending" selected={todo.status === Status.PENDING}>Pending</option>
								<option value="in_progress" selected={todo.status === Status.IN_PROGRESS}>In Progress</option>
								<option value="blocked" selected={todo.status === Status.BLOCKED}>Blocked</option>
								<option value="done" selected={todo.status === Status.DONE}>Done</option>
								<option value="cancelled" selected={todo.status === Status.CANCELLED}>Cancelled</option>
							</select>
							<button type="submit" class="rounded bg-gray-200 px-2 py-1 text-xs hover:bg-gray-300">Save</button>
						</form>

						<!-- Star rating -->
						<form method="POST" action="?/setRating" use:enhance class="flex items-center gap-2">
							<input type="hidden" name="todoId" value={todo.id} />
							<span class="text-xs text-gray-500 shrink-0">Rating:</span>
							<select name="rating" class="rounded border px-2 py-1 text-xs">
								{#each [1, 2, 3, 4, 5] as n}
									<option value={n} selected={todo.rating === n}>{'★'.repeat(n)}</option>
								{/each}
							</select>
							<button type="submit" class="rounded bg-gray-200 px-2 py-1 text-xs hover:bg-gray-300">Rate</button>
						</form>

						<!-- Set progress -->
						<div>
							<button
								onclick={() => { showSetProgress[todo.id] = !showSetProgress[todo.id]; }}
								class="text-xs text-blue-500 hover:underline"
							>
								{showSetProgress[todo.id] ? '▲ Hide' : '▼ Set progress'}
							</button>
							{#if showSetProgress[todo.id]}
								<form method="POST" action="?/setProgress" use:enhance class="mt-2 flex flex-wrap gap-2 items-end">
									<input type="hidden" name="todoId" value={todo.id} />
									<select name="kind" class="rounded border px-2 py-1 text-xs">
										<option value="percent">Percent complete</option>
										<option value="note">Completion note</option>
									</select>
									<input
										name="value"
										placeholder="0–100 or note text"
										class="rounded border px-2 py-1 text-xs w-40"
									/>
									<button type="submit" class="rounded bg-blue-500 px-3 py-1 text-xs text-white hover:bg-blue-600">
										Set
									</button>
								</form>
							{/if}
						</div>

						<!-- Add label -->
						<div>
							<button
								onclick={() => { showAddLabel[todo.id] = !showAddLabel[todo.id]; }}
								class="text-xs text-green-600 hover:underline"
							>
								{showAddLabel[todo.id] ? '▲ Hide' : '+ Add label'}
							</button>
							{#if showAddLabel[todo.id]}
								<form method="POST" action="?/addLabel" use:enhance class="mt-2 flex gap-2 items-end flex-wrap">
									<input type="hidden" name="todoId" value={todo.id} />
									<input name="name" placeholder="Label name" class="rounded border px-2 py-1 text-xs w-28" />
									<div class="flex items-center gap-1 text-xs">
										<label for="color-{todo.id}" class="text-gray-500">Color:</label>
										<input type="color" id="color-{todo.id}" name="color" value="#3b82f6" class="h-6 w-8 cursor-pointer rounded border p-0" />
									</div>
									<button type="submit" class="rounded bg-green-500 px-3 py-1 text-xs text-white hover:bg-green-600">
										Add
									</button>
								</form>
							{/if}
						</div>

						<!-- Comments -->
						<div>
							<p class="text-xs font-semibold text-gray-500 uppercase mb-2">
								Comments ({todo.comments.length})
							</p>
							{#if todo.comments.length > 0}
								<ul class="space-y-2 mb-3">
									{#each todo.comments as comment}
										<li class="rounded border bg-white px-3 py-2">
											<div class="flex items-baseline justify-between gap-2">
												<span class="text-xs font-medium text-gray-700">{comment.author}</span>
												<span class="text-xs text-gray-400">{fmtTs(comment.createdAt)}</span>
											</div>
											<p class="mt-0.5 text-sm text-gray-800">{comment.body}</p>
											{#if (comment.rating ?? 0) > 0}
												<p class="mt-0.5 text-xs text-yellow-500">{stars(comment.rating ?? 0)}</p>
											{/if}
										</li>
									{/each}
								</ul>
							{/if}

							<!-- Add comment toggle -->
							<button
								onclick={() => { showAddComment[todo.id] = !showAddComment[todo.id]; }}
								class="text-xs text-blue-500 hover:underline"
							>
								{showAddComment[todo.id] ? '▲ Hide' : '+ Add comment'}
							</button>
							{#if showAddComment[todo.id]}
								<form method="POST" action="?/addComment" use:enhance class="mt-2 space-y-2">
									<input type="hidden" name="todoId" value={todo.id} />
									<div class="flex gap-2">
										<input name="author" placeholder="Your name" class="w-32 rounded border px-2 py-1 text-xs" />
										<select name="rating" class="rounded border px-2 py-1 text-xs">
											<option value="0">No rating</option>
											{#each [1, 2, 3, 4, 5] as n}
												<option value={n}>{'★'.repeat(n)}</option>
											{/each}
										</select>
									</div>
									<textarea
										name="body"
										placeholder="Write a comment…"
										rows="2"
										class="w-full rounded border px-2 py-1 text-xs"
									></textarea>
									<button
										type="submit"
										class="rounded bg-blue-500 px-3 py-1 text-xs text-white hover:bg-blue-600"
									>
										Post
									</button>
								</form>
							{/if}
						</div>
					</div>
				{/if}
			</li>
		{/each}
	</ul>

	{#if data.todos.length === 0}
		<p class="py-12 text-center text-sm text-gray-400">No todos yet. Create one above.</p>
	{/if}
</main>
