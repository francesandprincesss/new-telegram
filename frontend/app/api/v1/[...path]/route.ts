<<<<<<< HEAD
import { NextRequest, NextResponse } from "next/server";
=======
import { status } from "@grpc/grpc-js";
import { NextRequest, NextResponse } from "next/server";
import { isFields, subscribe, unary, type Fields } from "../../../../lib/grpc";

export const runtime = "nodejs";
>>>>>>> origin/feature/message-and-event

const cookieName = "chat_session";
const uuid = "[a-fA-F0-9-]{36}";
const routes: Record<string, RegExp> = {
  GET: new RegExp(`^(?:users/(?:me|find|${uuid})|dialogs(?:/${uuid}/messages)?|events)$`),
  POST: new RegExp(`^(?:auth/(?:login|register)|dialogs(?:/${uuid}/(?:messages|read))?)$`),
  PUT: new RegExp(`^(?:presence/status|messages/${uuid}/reaction)$`),
  DELETE: new RegExp(`^(?:auth/session|messages/${uuid}/reaction)$`),
};
<<<<<<< HEAD

function failure(status: number, error: string) {
  return NextResponse.json({ error }, { status, headers: { "Cache-Control": "no-store" } });
=======
const noStore = { "Cache-Control": "no-store" };

class RequestError extends Error {
  constructor(readonly status: number, message: string) { super(message); }
}

function failure(status: number, error: string) {
  return NextResponse.json({ error }, { status, headers: noStore });
}

async function bodyFields(request: NextRequest): Promise<Fields> {
  if (request.headers.get("content-type")?.split(";")[0] !== "application/json") {
    throw new RequestError(415, "Ожидается JSON");
  }
  const reader = request.body?.getReader();
  if (!reader) throw new RequestError(400, "Ожидается JSON-объект");
  const decoder = new TextDecoder();
  let size = 0;
  let body = "";
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > 64 * 1024) {
        await reader.cancel();
        throw new RequestError(413, "Данные слишком велики");
      }
      body += decoder.decode(value, { stream: true });
    }
    const result: unknown = JSON.parse(body + decoder.decode());
    if (!isFields(result)) throw new RequestError(400, "Ожидается JSON-объект");
    return result;
  } finally {
    reader.releaseLock();
  }
}

function stringField(body: Fields, key: string) {
  const value = body[key];
  if (typeof value !== "string") throw new RequestError(400, `${key} должен быть строкой`);
  return value;
}

function pagination(query: URLSearchParams) {
  const size = query.get("page_size");
  if (size !== null && (!/^\d+$/.test(size) || Number(size) < 1 || Number(size) > 15)) {
    throw new RequestError(400, "Размер страницы должен быть от 1 до 15");
  }
  return { page_size: size === null ? 0 : Number(size), page_token: query.get("page_token") ?? "" };
}

function readFields(body: Fields) {
  if ("up_to_message_id" in body && !("message_ids" in body)) {
    return { up_to_message_id: stringField(body, "up_to_message_id") };
  }
  const ids = body.message_ids;
  if ("up_to_message_id" in body || !Array.isArray(ids) || !ids.length ||
    ids.length > 100 || !ids.every(id => typeof id === "string")) {
    throw new RequestError(400, "Укажите от 1 до 100 идентификаторов сообщений");
  }
  return { message_ids: ids };
}

function rpcRequest(method: string, path: string[], query: URLSearchParams, body: Fields): [string, string, Fields] {
  const [resource, id, action] = path;
  switch (resource) {
    case "auth":
      return ["AuthService", id === "register" ? "Register" : "Login",
        { username: stringField(body, "username"), password: stringField(body, "password") }];
    case "users":
      if (id === "me") return ["UserService", "GetMe", {}];
      if (id === "find") return ["UserService", "FindUser", { username: query.get("username") ?? "" }];
      return ["UserService", "GetUser", { user_id: id }];
    case "dialogs":
      if (!id) {
        return method === "GET" ? ["ChatService", "ListDialogs", pagination(query)] :
          ["ChatService", "CreateDirectDialog", { other_user_id: stringField(body, "other_user_id") }];
      }
      if (action === "read") return ["ReadReceiptService", "MarkRead", { dialog_id: id, ...readFields(body) }];
      if (method === "GET") return ["MessageService", "ListMessages", { dialog_id: id, ...pagination(query) }];
      return ["MessageService", "SendMessage", { dialog_id: id, body: stringField(body, "body") }];
    case "presence":
      return ["PresenceService", "SetStatus", { status: "PRESENCE_STATUS_" + stringField(body, "status") }];
    case "messages":
      return method === "DELETE" ? ["ReactionService", "RemoveReaction", { message_id: id }] :
        ["ReactionService", "SetReaction", { message_id: id, reaction: "REACTION_TYPE_" + stringField(body, "reaction") }];
    default:
      throw new RequestError(404, "Маршрут не найден");
  }
}

function grpcFailure(error: unknown): NextResponse {
  if (error instanceof RequestError) return failure(error.status, error.message);
  if (error instanceof SyntaxError) return failure(400, "Некорректный JSON");
  const code = isFields(error) ? error.code : undefined;
  switch (code) {
    case status.INVALID_ARGUMENT: return failure(400, "Проверьте введённые данные");
    case status.UNAUTHENTICATED: return failure(401, "Войдите в аккаунт");
    case status.PERMISSION_DENIED: return failure(403, "Доступ к этой операции закрыт");
    case status.NOT_FOUND: return failure(404, "Запись не найдена");
    case status.ALREADY_EXISTS: return failure(409, "Запись уже существует");
    case status.RESOURCE_EXHAUSTED: return failure(429, "Слишком много запросов");
    case status.DEADLINE_EXCEEDED: return failure(504, "Сервер чатов не ответил вовремя");
    default: return failure(502, "Сервер чатов недоступен");
  }
>>>>>>> origin/feature/message-and-event
}

async function proxy(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  const endpoint = path.join("/");
  const method = request.method;
  if (!routes[method]?.test(endpoint)) return failure(404, "Маршрут не найден");

  const origin = request.headers.get("origin");
  const publicOrigin = process.env.CHAT_APP_ORIGIN ??
    `${request.nextUrl.protocol}//${request.headers.get("host") ?? request.nextUrl.host}`;
  if (method !== "GET" && ((origin && origin !== publicOrigin) || request.headers.get("sec-fetch-site") === "cross-site")) {
    return failure(403, "Запрос с другого сайта отклонён");
  }

  const cookieOptions = {
    httpOnly: true, sameSite: "strict" as const, path: "/api/v1",
    secure: publicOrigin.startsWith("https://"),
  };
  if (endpoint === "auth/session") {
    const response = new NextResponse(null, { status: 204 });
    response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
    return response;
  }

  const auth = endpoint.startsWith("auth/");
  const token = request.cookies.get(cookieName)?.value;
  if (!auth && !token) return failure(401, "Войдите в аккаунт");

<<<<<<< HEAD
  const headers = new Headers({ accept: endpoint === "events" ? "text/event-stream" : "application/json" });
  let body: string | undefined;
  if (method === "POST" || method === "PUT") {
    if (request.headers.get("content-type")?.split(";")[0] !== "application/json") {
      return failure(415, "Ожидается JSON");
    }
    // A bounded reader also covers requests without Content-Length.
    const reader = request.body?.getReader();
    const decoder = new TextDecoder();
    let size = 0;
    body = "";
    if (reader) {
      try {
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          size += value.byteLength;
          if (size > 64 * 1024) {
            await reader.cancel();
            return failure(413, "Данные слишком велики");
          }
          body += decoder.decode(value, { stream: true });
        }
        body += decoder.decode();
      } finally {
        reader.releaseLock();
      }
    }
    headers.set("content-type", "application/json");
  }
  if (!auth) headers.set("authorization", `Bearer ${token}`);

  let upstream: Response;
  try {
    const url = new URL(`/api/v1/${endpoint}`, process.env.CHAT_API_ORIGIN ?? "http://127.0.0.1:8080");
    url.search = request.nextUrl.search;
    const signal = endpoint === "events"
      ? request.signal
      : AbortSignal.any([request.signal, AbortSignal.timeout(17_000)]);
    upstream = await fetch(url, { method, headers, body, signal, redirect: "error", cache: "no-store" });
  } catch {
    return failure(502, "Сервер чатов недоступен");
  }

  if (auth && upstream.ok) {
    try {
      const { access_token, expires_at } = await upstream.json();
      const expires = new Date(expires_at);
      if (typeof access_token !== "string" || !access_token || !Number.isFinite(expires.getTime())) {
        return failure(502, "Некорректный ответ сервера");
      }
      const response = NextResponse.json({ expires_at }, {
        status: upstream.status, headers: { "Cache-Control": "no-store" },
      });
      response.cookies.set(cookieName, access_token, { ...cookieOptions, expires });
      return response;
    } catch {
      return failure(502, "Некорректный ответ сервера");
    }
  }

  const response = new NextResponse(upstream.body, {
    status: upstream.status,
    headers: {
      "Content-Type": upstream.headers.get("content-type") ?? "application/json",
      "Cache-Control": "no-store",
      "X-Accel-Buffering": "no",
    },
  });
  if (upstream.status === 401 && !auth) {
    response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
  }
  return response;
=======
  try {
    if (!auth && token && !/^[A-Za-z0-9._-]+$/.test(token)) {
      throw new RequestError(401, "Войдите в аккаунт");
    }
    if (endpoint === "events" && token) {
      return new NextResponse(await subscribe(token, request.signal), {
        headers: { ...noStore, "Content-Type": "text/event-stream; charset=utf-8", "X-Accel-Buffering": "no" },
      });
    }
    const body = method === "POST" || method === "PUT" ? await bodyFields(request) : {};
    const [service, rpc, fields] = rpcRequest(method, path, request.nextUrl.searchParams, body);
    const result = await unary(service, rpc, fields, auth ? undefined : token, request.signal);

    if (auth) {
      const { access_token, expires_at } = result;
      if (typeof access_token !== "string" || !access_token || typeof expires_at !== "string" ||
        !Number.isFinite(Date.parse(expires_at))) {
        return failure(502, "Некорректный ответ сервера");
      }
      const response = NextResponse.json({ expires_at }, {
        status: endpoint === "auth/register" ? 201 : 200, headers: noStore,
      });
      response.cookies.set(cookieName, access_token, { ...cookieOptions, expires: new Date(expires_at) });
      return response;
    }

    return NextResponse.json(result, {
      status: rpc === "SendMessage" ? 201 : 200, headers: noStore,
    });
  } catch (error) {
    const response = grpcFailure(error);
    if (!auth && response.status === 401) {
      response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
    }
    return response;
  }
>>>>>>> origin/feature/message-and-event
}

export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const DELETE = proxy;
