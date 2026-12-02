export type Status = "ONLINE" | "IDLE" | "DND" | "OFFLINE";
export type ReactionKind = "LIKE" | "LOVE" | "LAUGH" | "WOW";

export interface User {
  id: string;
  username: string;
  status: Status;
  last_seen_at: string | null;
}

export interface Reaction {
  message_id: string;
  user_id: string;
  reaction: ReactionKind;
  created_at: string;
  updated_at: string;
}

export interface Message {
  id: string;
  dialog_id: string;
  sender_id: string;
  body: string;
  created_at: string;
  read_at: string | null;
  reactions: Reaction[];
}

export interface Dialog {
  id: string;
  peer: User;
  last_message: Message | null;
  unread_count: number;
  created_at: string;
  updated_at: string;
}

export type PageInfo = { next_page_token: string };

export const statusLabels: Record<Status, string> = {
  ONLINE: "В сети",
  IDLE: "Отошёл",
  DND: "Не беспокоить",
  OFFLINE: "Не в сети",
};

export const reactions: { kind: ReactionKind; icon: string; label: string }[] = [
  { kind: "LIKE", icon: "👍", label: "Нравится" },
  { kind: "LOVE", icon: "❤️", label: "Любовь" },
  { kind: "LAUGH", icon: "😄", label: "Смешно" },
  { kind: "WOW", icon: "😮", label: "Удивление" },
];

function compareTime(a: string, b: string) {
  // Date truncates the fractional part past milliseconds, but PostgreSQL stores microseconds.
  const submillis = (value: string) => (value.match(/\.([0-9]+)/)?.[1] ?? "").padEnd(9, "0").slice(3);
  return Date.parse(a) - Date.parse(b) || submillis(a).localeCompare(submillis(b));
}

export function mergeMessages(previous: Message[], fresh: Message[]) {
  const messages = new Map(previous.map(message => [message.id, message]));
<<<<<<< HEAD
  for (const message of fresh) messages.set(message.id, message);
=======
  for (const message of fresh) {
    const readAt = message.read_at ?? messages.get(message.id)?.read_at ?? null;
    messages.set(message.id, { ...message, read_at: readAt });
  }
>>>>>>> origin/feature/message-and-event
  return [...messages.values()].sort((a, b) =>
    compareTime(a.created_at, b.created_at) || a.id.localeCompare(b.id)
  );
}

export function mergeDialogs(previous: Dialog[], fresh: Dialog[]) {
  const dialogs = new Map(previous.map(dialog => [dialog.id, dialog]));
  for (const dialog of fresh) dialogs.set(dialog.id, dialog);
  return [...dialogs.values()].sort((a, b) =>
    compareTime(b.updated_at, a.updated_at) || b.id.localeCompare(a.id)
  );
}

<<<<<<< HEAD
export function validateCredentials(username: string, password: string) {
  if (!/^[A-Za-z0-9_]{3,32}$/.test(username)) {
    return "Имя пользователя должно содержать 3–32 латинские буквы, цифры или подчёркивания";
  }
  const bytes = new TextEncoder().encode(password).length;
  if (bytes < 8 || bytes > 72) return "Длина пароля должна быть от 8 до 72 байт";
=======
export function validateCredentials(username: string, password: string, mode: "register" | "login" = "register") {
  if (!/^[A-Za-z0-9_]{3,32}$/.test(username)) {
    return "Имя пользователя должно содержать 3–32 латинские буквы, цифры или подчёркивания";
  }
  const characters = [...password].length;
  if (mode === "register" && characters < 8) return "Пароль должен содержать минимум 8 символов";
  if (characters > 72) return "Пароль должен содержать не более 72 символов";
>>>>>>> origin/feature/message-and-event
  return "";
}

export function validateMessage(body: string) {
  if (!body.trim()) return "Введите сообщение";
  if ([...body.trim()].length > 4000) return "Сообщение должно содержать не более 4000 символов";
  return "";
}
