// Mirrors internal/transport/httpapi/dto.go. Keep both in sync.

export interface User {
  id: number;
  firstName: string;
  lastName?: string;
  username?: string;
  languageCode?: string;
  photoUrl?: string;
}

export interface Schedule {
  workDays: number[];
  morning: string;
  deadline: string;
  checkins: string[];
  evening: string;
  summary: string;
  weekly: string;
}

export interface Team {
  id: string;
  name: string;
  isOwner: boolean;
  role: "owner" | "member";
  displayName: string;
  participates: boolean;
  membershipId: string;
  startDate: string;
  timezone: string;
  today: string;
  schedule: Schedule;
  leaveApproval: boolean;
  hasGroup: boolean;
  groupTitle?: string;
  inviteKey?: string;
  manualApproval: boolean;
}

export interface Limits {
  maxTasks: number;
  taskMaxLen: number;
  noteMaxLen: number;
  displayNameMax: number;
  leaveDaysAhead: number;
  failReasons: string[];
  progress: number[];
  stuckCarryDays: number;
}

export interface Me {
  user: User;
  teams: Team[];
  activeTeam?: string;
  botUsername?: string;
  limits: Limits;
}

export type Final = "done" | "partial" | "not_done";

export interface Task {
  id: number;
  text: string;
  important: boolean;
  progress: number | null;
  final?: Final;
  effectiveFinal?: Final;
  reason?: string;
  source: "new" | "carried";
  carriedDays: number;
  addedLate: boolean;
  doneAt?: string;
  ownerNote?: string;
  /** board item this task works on */
  itemId?: string;
}

export interface Counts {
  total: number;
  done: number;
  partial: number;
  notDone: number;
  unknown: number;
  /** (done + partial / 2) / total */
  rate: number;
}

export interface Plan {
  date: string;
  status: "submitted" | "late" | "missing" | "leave";
  submittedAt?: string;
  reportStatus?: "on_time" | "late";
  reportedAt?: string;
  note?: string;
  stuck: boolean;
  halfLeave: boolean;
  attachments: number;
  tasks: Task[];
  counts: Counts;
}

export type Phase = "off" | "leave" | "before" | "planning" | "working" | "evening" | "late_report" | "closed";

export interface Window {
  phase: Phase;
  planWindowOpen: boolean;
  reportAccepted: boolean;
  reportOnTime: boolean;
  morningAt: string;
  deadlineAt: string;
  eveningAt: string;
  summaryAt: string;
  closeAt: string;
}

export interface CarryTask {
  text: string;
  important: boolean;
  carriedDays: number;
}

export interface Today {
  date: string;
  now: string;
  workDay: boolean;
  onLeave: boolean;
  participates: boolean;
  window: Window;
  plan: Plan | null;
  carry: CarryTask[];
}

export interface Leave {
  date: string;
  half: boolean;
  note?: string;
  status: "registered" | "approved" | "rejected" | "cancelled";
  createdAt: string;
  decidedAt?: string;
}

export interface Day {
  date: string;
  workDay: boolean;
  leave?: Leave;
  plan?: Plan;
}

export interface History {
  from: string;
  to: string;
  today: string;
  days: Day[];
}

export interface Weekly {
  counts: Counts;
  activeDays: number;
  punctualDays: number;
  punctuality: number;
  streak: number;
  leaveDays: number;
  topReason?: string;
  reasonCounts: Record<string, number>;
  stuck: string[];
  bestDay?: string;
  bestDayRate: number;
}

export interface DayStat {
  date: string;
  workDay: boolean;
  onLeave: boolean;
  planned: boolean;
  planOnTime: boolean;
  reported: boolean;
  counts: Counts;
}

export interface Week {
  weekStart: string;
  weekEnd: string;
  upTo: string;
  this: Weekly | null;
  prev: Weekly | null;
  days: DayStat[];
}

export interface Pulse {
  date: string;
  workDay: boolean;
  members: number;
  submitted: number;
  reported: number;
  onLeave: number;
  counts: Counts;
}

export interface Leaves {
  upcoming: Leave[];
  selectable: string[];
  approvalRequired: boolean;
}

export interface Member {
  membershipId: string;
  displayName: string;
  role: "owner" | "member";
  participates: boolean;
  joinedAt: string;
  startDate: string;
}

export interface TeamRow {
  member: Member;
  plan: Plan | null;
  leave?: Leave;
  blocked: boolean;
}

export interface TeamToday {
  date: string;
  workDay: boolean;
  window: Window;
  rows: TeamRow[];
  counts: Counts;
}

export interface MemberWeek {
  member: Member;
  this: Weekly;
  prev: Weekly | null;
}

export interface TeamWeek {
  weekStart: string;
  weekEnd: string;
  upTo: string;
  team: Weekly;
  prevTeam: Weekly | null;
  mostPunctual?: string;
  mostPunctualDays: number;
  members: MemberWeek[];
}

export interface TeamLeave {
  member: Member;
  leave: Leave;
}

// ---- board

export type ItemStatus = "todo" | "doing" | "review" | "done";
export type Priority = "urgent" | "high" | "normal";
export type Size = "" | "s" | "m" | "l";

export interface Item {
  id: string;
  title: string;
  description?: string;
  checklist: { text: string; done: boolean }[];
  priority: Priority;
  size?: Size;
  status: ItemStatus;
  /** days an open item may wait to be taken; 0 = no limit */
  pickDays: number;
  /** days to finish once taken; 0 = no limit */
  doneDays: number;
  /** last day to take it, while open */
  pickBy?: string;
  /** last day to finish, while assigned */
  dueDate?: string;
  /** most the item is worth (0 = no points) */
  points: number;
  /** points the owner gave for the finished work */
  awarded?: number;
  /** submitted work met its due date */
  onTime?: boolean;
  /** empty: open for anyone to pick */
  assigneeId?: string;
  assigneeName?: string;
  createdAt: string;
  updatedAt: string;
  startedAt?: string;
  doneAt?: string;
}

export interface Board {
  items: Item[];
  members: { membershipId: string; displayName: string }[];
  /** the caller owns the team */
  canManage: boolean;
  /** the caller's membership id */
  me: string;
}

export interface BoardPoints {
  start: string;
  end: string;
  current: number;
  previous: number;
  total: number;
  boardTotal: number;
  weekBoardTotal: number;
}

export interface ItemInput {
  title: string;
  description: string;
  checklist: string[];
  priority: Priority;
  size: Size;
  pickDays: number;
  doneDays: number;
  points: number;
  assigneeId: string;
}

export interface WeekGoal {
  title: string;
  group: string;
  criteria: string;
  ownerId: string;
  ownerName: string;
  reviewerId: string;
  reviewerName: string;
  target: number;
  dueDay: number;
  points: number;
}

export interface WeekWork {
  id: string;
  goal: number;
  title: string;
  memberId: string;
  memberName: string;
  status: "draft" | "review" | "done";
  evidence?: string;
  submittedOn?: string;
  points: number;
}

export interface WeekBoard {
  revision: number;
  goals: WeekGoal[] | null;
  work: WeekWork[] | null;
}

export interface WeekBoardView {
  board: WeekBoard | null;
  start: string;
  current: boolean;
}

export type WeekWorkAction = { id: string } & (
  { kind: "create"; goal: number; text: string } | { kind: "submit"; text: string } | { kind: "approve" | "return"; revision: number }
);
