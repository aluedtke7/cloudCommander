/** What tabs and titles need to know about the dashboards of the user, by ID. */
export const ownNames = $state<{ all: Record<string, { name: string; stages: string[] } | undefined> }>({ all: {} });
