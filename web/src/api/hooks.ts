import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { ApiError, request } from "./client";
import type {
  Board,
  BoardPoints,
  Final,
  ItemInput,
  ItemStatus,
  History,
  Leaves,
  Me,
  Member,
  Plan,
  Pulse,
  Team,
  TeamLeave,
  TeamToday,
  TeamWeek,
  Today,
  Week,
  WeekBoard,
  WeekBoardView,
  WeekGoal,
  WeekWorkAction,
} from "./types";

export const keys = {
  me: ["me"] as const,
  today: (t: string) => ["team", t, "today"] as const,
  history: (t: string, from: string, to: string) => ["team", t, "history", from, to] as const,
  week: (t: string, date: string) => ["team", t, "week", date] as const,
  pulse: (t: string) => ["team", t, "pulse"] as const,
  leaves: (t: string) => ["team", t, "leaves"] as const,
  adminToday: (t: string) => ["team", t, "admin", "today"] as const,
  adminWeek: (t: string, date: string) => ["team", t, "admin", "week", date] as const,
  adminMembers: (t: string) => ["team", t, "admin", "members"] as const,
  adminLeaves: (t: string) => ["team", t, "admin", "leaves"] as const,
  board: (t: string) => ["team", t, "board"] as const,
  boardPoints: (t: string) => ["team", t, "points"] as const,
};

const T = (team: string) => `/teams/${encodeURIComponent(team)}`;

// ---- queries

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: () => request<Me>("GET", "/me"), staleTime: 60_000 });

export const useToday = (team: string) =>
  useQuery({ queryKey: keys.today(team), queryFn: () => request<Today>("GET", `${T(team)}/today`), refetchInterval: 60_000 });

export const useHistory = (team: string, from: string, to: string) =>
  useQuery({
    queryKey: keys.history(team, from, to),
    queryFn: () => request<History>("GET", `${T(team)}/history?from=${from}&to=${to}`),
    placeholderData: (prev) => prev,
  });

export const useWeek = (team: string, date: string) =>
  useQuery({
    queryKey: keys.week(team, date),
    queryFn: () => request<Week>("GET", `${T(team)}/week?date=${date}`),
    placeholderData: (prev) => prev,
  });

export const usePulse = (team: string) =>
  useQuery({ queryKey: keys.pulse(team), queryFn: () => request<Pulse>("GET", `${T(team)}/pulse`) });

export const useLeaves = (team: string) =>
  useQuery({ queryKey: keys.leaves(team), queryFn: () => request<Leaves>("GET", `${T(team)}/leaves`) });

export const useAdminToday = (team: string, enabled: boolean) =>
  useQuery({
    queryKey: keys.adminToday(team),
    queryFn: () => request<TeamToday>("GET", `${T(team)}/admin/today`),
    enabled,
    refetchInterval: 60_000,
  });

export const useAdminWeek = (team: string, date: string, enabled: boolean) =>
  useQuery({
    queryKey: keys.adminWeek(team, date),
    queryFn: () => request<TeamWeek>("GET", `${T(team)}/admin/week?date=${date}`),
    enabled,
    placeholderData: (prev) => prev,
  });

export const useAdminMembers = (team: string, enabled: boolean) =>
  useQuery({ queryKey: keys.adminMembers(team), queryFn: () => request<Member[]>("GET", `${T(team)}/admin/members`), enabled });

export const useAdminLeaves = (team: string, enabled: boolean) =>
  useQuery({ queryKey: keys.adminLeaves(team), queryFn: () => request<TeamLeave[]>("GET", `${T(team)}/admin/leaves`), enabled });

// ---- mutations on the caller's own day

/** Every plan change returns the fresh "today" view; derived views are refreshed lazily. */
function afterPlanChange(qc: QueryClient, team: string, today: Today) {
  qc.setQueryData(keys.today(team), today);
  void qc.invalidateQueries({ queryKey: ["team", team], predicate: (q) => q.queryKey[2] !== "today" });
}

export function useAddTasks(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { text: string; replace?: boolean }) =>
      request<Today>("POST", `${T(team)}/plan/tasks`, { text: v.text, replace: !!v.replace }),
    onSuccess: (d) => afterPlanChange(qc, team, d),
  });
}

export function useCarry(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => request<Today>("POST", `${T(team)}/plan/carry`, {}),
    onSuccess: (d) => afterPlanChange(qc, team, d),
  });
}

/** Optimistically patches one task; rolls back if the server refuses. */
function patchTask(qc: QueryClient, team: string, taskId: number, patch: (t: Plan["tasks"][number]) => void) {
  const key = keys.today(team);
  const prev = qc.getQueryData<Today>(key);
  if (prev?.plan) {
    const next = structuredClone(prev);
    const t = next.plan!.tasks.find((x) => x.id === taskId);
    if (t) patch(t);
    qc.setQueryData(key, next);
  }
  return { prev };
}

export function useSetStatus(team: string, date: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { taskId: number; status: Final; reason?: string }) =>
      request<Today>("POST", `${T(team)}/plans/${date}/tasks/${v.taskId}/status`, { status: v.status, reason: v.reason ?? "" }),
    onMutate: async (v) => {
      await qc.cancelQueries({ queryKey: keys.today(team) });
      return patchTask(qc, team, v.taskId, (t) => {
        t.final = v.status;
        t.effectiveFinal = v.status;
        if (v.status === "done") t.progress = 100;
      });
    },
    onError: (_e, _v, ctx) => ctx?.prev && qc.setQueryData(keys.today(team), ctx.prev),
    onSuccess: (d) => afterPlanChange(qc, team, d),
  });
}

export function useSetProgress(team: string, date: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { taskId: number; progress: number }) =>
      request<Today>("POST", `${T(team)}/plans/${date}/tasks/${v.taskId}/progress`, { progress: v.progress }),
    onSuccess: (d) => afterPlanChange(qc, team, d),
  });
}

export function useSubmitReport(team: string, date: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (note: string) => request<Today>("POST", `${T(team)}/plans/${date}/report`, { note }),
    onSuccess: (d) => afterPlanChange(qc, team, d),
  });
}

export function useStuck(team: string, date: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (taskId: number) => request<Today>("POST", `${T(team)}/plans/${date}/stuck`, { taskId }),
    onSuccess: (d) => afterPlanChange(qc, team, d),
  });
}

// ---- leaves and profile

export function useRequestLeave(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { dates: string[]; half: boolean; note: string }) => request<Leaves>("POST", `${T(team)}/leaves`, v),
    onSuccess: (d) => {
      qc.setQueryData(keys.leaves(team), d);
      void qc.invalidateQueries({ queryKey: ["team", team] });
    },
  });
}

export function useCancelLeave(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (date: string) => request<Leaves>("POST", `${T(team)}/leaves/${date}/cancel`, {}),
    onSuccess: (d) => {
      qc.setQueryData(keys.leaves(team), d);
      void qc.invalidateQueries({ queryKey: ["team", team] });
    },
  });
}

export function useRename(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (displayName: string) => request<Team>("PUT", `${T(team)}/profile`, { displayName }),
    onSuccess: (t) => {
      qc.setQueryData<Me>(keys.me, (me) => (me ? { ...me, teams: me.teams.map((x) => (x.id === t.id ? t : x)) } : me));
      void qc.invalidateQueries({ queryKey: ["team", team, "admin"] });
    },
  });
}

// ---- owner

export function useRemind(team: string) {
  return useMutation({
    mutationFn: (membershipId: string) => request<{ ok: boolean }>("POST", `${T(team)}/admin/members/${membershipId}/remind`, {}),
  });
}

export function useOwnerNote(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { membershipId: string; date: string; taskId: number; note: string }) =>
      request<Plan>("POST", `${T(team)}/admin/plans/${v.membershipId}/${v.date}/tasks/${v.taskId}/note`, { note: v.note }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.adminToday(team) }),
  });
}

export function useDecideLeave(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { membershipId: string; date: string; approve: boolean }) =>
      request<TeamLeave[]>("POST", `${T(team)}/admin/leaves/${v.membershipId}/${v.date}/decide`, { approve: v.approve }),
    onSuccess: (d) => {
      qc.setQueryData(keys.adminLeaves(team), d);
      void qc.invalidateQueries({ queryKey: keys.adminToday(team) });
    },
  });
}

// ---- board

export const useBoard = (team: string) =>
  useQuery({ queryKey: keys.board(team), queryFn: () => request<Board>("GET", `${T(team)}/board`), refetchInterval: 60_000 });

export const useBoardPoints = (team: string) =>
  useQuery({ queryKey: keys.boardPoints(team), queryFn: () => request<BoardPoints>("GET", `${T(team)}/points`), refetchInterval: 60_000 });

/** Every board change answers with the whole board. */
function useBoardMutation<V>(team: string, fn: (v: V) => Promise<Board>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (b) => {
      qc.setQueryData(keys.board(team), b);
      void qc.invalidateQueries({ queryKey: keys.boardPoints(team) });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === "item_changed") {
        void qc.invalidateQueries({ queryKey: keys.board(team) });
      }
    },
  });
}

export const useCreateItem = (team: string) => useBoardMutation(team, (v: ItemInput) => request<Board>("POST", `${T(team)}/items`, v));
export const useUpdateItem = (team: string) =>
  useBoardMutation(team, (v: { id: string; input: ItemInput }) => request<Board>("PUT", `${T(team)}/items/${v.id}`, v.input));

export type ItemActionInput =
  | { id: string; action: "pick" | "release" | "archive" }
  | { id: string; action: "move"; status: ItemStatus }
  | { id: string; action: "check"; index: number; done: boolean }
  | { id: string; action: "assign"; assigneeId: string }
  | { id: string; action: "award"; auto: true };

/** Small actions on one board item. */
export const useItemAction = (team: string) =>
  useBoardMutation(team, (v: ItemActionInput) => {
    const { id, action, ...body } = v;
    return request<Board>("POST", `${T(team)}/items/${id}/${action}`, body);
  });

export function useAddItemsToPlan(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (itemIds: string[]) => request<Today>("POST", `${T(team)}/plan/items`, { itemIds }),
    onSuccess: (d) => {
      afterPlanChange(qc, team, d);
      void qc.invalidateQueries({ queryKey: keys.board(team) });
    },
  });
}

const weekBoardKey = (team: string) => ["team", team, "week-board"] as const;
const weekTemplateKey = (team: string) => [...weekBoardKey(team), "template"] as const;

export const useWeekBoard = (team: string, date: string) =>
  useQuery({
    queryKey: [...weekBoardKey(team), date],
    queryFn: () => request<WeekBoardView>("GET", `${T(team)}/week-board?date=${encodeURIComponent(date)}`),
    refetchInterval: 60_000,
  });

export const useWeekTemplate = (team: string) =>
  useQuery({
    queryKey: weekTemplateKey(team),
    queryFn: () => request<WeekBoard | null>("GET", `${T(team)}/week-board/template`),
  });

export function useSaveWeekTemplate(team: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { revision: number; goals: WeekGoal[] }) => request<void>("PUT", `${T(team)}/week-board/template`, body),
    onSuccess: () => qc.invalidateQueries({ queryKey: weekBoardKey(team) }),
  });
}

export function useUpdateWeekWork(team: string, start: string) {
  const qc = useQueryClient();
  const refresh = () => qc.invalidateQueries({ queryKey: [...weekBoardKey(team), start] });
  return useMutation({
    mutationFn: (action: WeekWorkAction) => request<void>("POST", `${T(team)}/week-board/${start}/work`, action),
    onSuccess: (_data, action) => {
      if (action.kind === "approve") void qc.invalidateQueries({ queryKey: keys.boardPoints(team) });
      return refresh();
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) void refresh();
    },
  });
}
