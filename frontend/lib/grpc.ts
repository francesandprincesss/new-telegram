import { Client, credentials, Metadata, status, type MethodDefinition } from "@grpc/grpc-js";
import { loadSync, type PackageDefinition } from "@grpc/proto-loader";
import { resolve } from "node:path";

export type Fields = Record<string, unknown>;

const protoFiles = ["auth", "user", "chat", "message", "receipt", "reaction", "presence", "event"];
const timeoutMs = 8000;
let transport: { schema: PackageDefinition; client: Client } | undefined;

function connect(service: string, method: string) {
  if (!transport) {
    const directory = process.env.CHAT_PROTO_DIR ?? resolve(process.cwd(), "../proto");
    const schema = loadSync(protoFiles.map(name => resolve(directory, "chat/v1", name + ".proto")), {
      includeDirs: [directory], keepCase: true, longs: String, enums: String, defaults: true,
    });
    transport = {
      schema,
      client: new Client(process.env.CHAT_GRPC_TARGET ?? "127.0.0.1:50051", credentials.createInsecure()),
    };
  }
  const methods = transport.schema["chat.v1." + service] as Record<string, MethodDefinition<Fields, Fields>>;
  return { client: transport.client, rpc: methods[method] };
}

function authorization(token?: string) {
  const metadata = new Metadata();
  if (token) metadata.set("authorization", "Bearer " + token);
  return metadata;
}

const timestamps = new Set(["created_at", "updated_at", "expires_at", "last_seen_at", "read_at", "occurred_at"]);

export function isFields(value: unknown): value is Fields {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function jsonValue(value: unknown, key = ""): unknown {
  if (value === null || value === undefined) return null;
  if (timestamps.has(key) && isFields(value)) {
    const seconds = Number(value.seconds);
    const nanos = String(value.nanos ?? 0).padStart(9, "0");
    // Preserve PostgreSQL's sub-millisecond ordering in the browser.
    return new Date(seconds * 1000).toISOString().replace(".000Z", "." + nanos + "Z");
  }
  if (key === "unread_count" || key === "marked_count") return Number(value);
  if (key === "status" && typeof value === "string") return value.replace(/^PRESENCE_STATUS_/, "");
  if (key === "reaction" && typeof value === "string") return value.replace(/^REACTION_TYPE_/, "");
  if (Array.isArray(value)) return value.map(item => jsonValue(item));
  if (isFields(value)) return jsonFields(value);
  return value;
}

function jsonFields(value: Fields) {
  return Object.fromEntries(Object.entries(value).map(([key, field]) => [key, jsonValue(field, key)]));
}

export function unary(service: string, method: string, fields: Fields, token: string | undefined, signal: AbortSignal) {
  const { client, rpc } = connect(service, method);
  return new Promise<Fields>((resolve, reject) => {
    const cancel = () => call.cancel();
    const call = client.makeUnaryRequest(rpc.path, rpc.requestSerialize, rpc.responseDeserialize, fields,
      authorization(token), { deadline: Date.now() + timeoutMs }, (error, value) => {
        signal.removeEventListener("abort", cancel);
        if (error || !value) {
          reject(error ?? new Error("Missing gRPC response"));
          return;
        }
        try {
          resolve(jsonFields(value));
        } catch (error) {
          reject(error);
        }
      });
    signal.addEventListener("abort", cancel, { once: true });
    if (signal.aborted) cancel();
  });
}

function eventFrame(event: Fields) {
  const frames = [["message_created", "message.created"], ["messages_read", "messages.read"],
    ["reaction_changed", "reaction.changed"], ["presence_changed", "presence.changed"]];
  for (const [field, name] of frames) {
    const data = event[field];
    if (!isFields(data)) continue;
    let payload: Fields = data;
    if (field === "message_created" && isFields(data.message)) {
      const { id, ...message } = data.message;
      payload = { message_id: id, ...message };
    }
    if (field === "presence_changed" && isFields(data.user)) {
      const { id, status, last_seen_at } = data.user;
      payload = { user_id: id, status, last_seen_at };
    }
    return `event: ${name}\ndata: ${JSON.stringify({ event_id: event.event_id, occurred_at: event.occurred_at, type: name, payload })}\n\n`;
  }
  return "";
}

export function subscribe(token: string, signal: AbortSignal) {
  const { client, rpc } = connect("EventService", "SubscribeEvents");
  const call = client.makeServerStreamRequest(rpc.path, rpc.requestSerialize, rpc.responseDeserialize, {}, authorization(token));
  const encode = new TextEncoder();
  return new Promise<ReadableStream<Uint8Array>>((resolve, reject) => {
    let output: ReadableStreamDefaultController<Uint8Array> | undefined;
    let ended = false;
    let heartbeat: ReturnType<typeof setInterval> | undefined;
    const startup = setTimeout(() => {
      finish({ code: status.DEADLINE_EXCEEDED });
      call.cancel();
    }, timeoutMs);

    function finish(error?: unknown, canceled = false) {
      if (ended) return;
      ended = true;
      clearTimeout(startup);
      clearInterval(heartbeat);
      signal.removeEventListener("abort", abort);
      if (!output) reject(error ?? new Error("gRPC stream closed before becoming ready"));
      else if (!canceled) output.close();
    }

    function abort() {
      finish();
      call.cancel();
    }

    call.once("metadata", metadata => {
      if (ended || !metadata.get("chat-stream-ready").length) return;
      clearTimeout(startup);
      resolve(new ReadableStream<Uint8Array>({
        start(controller) {
          output = controller;
          output.enqueue(encode.encode(": connected\n\n"));
          heartbeat = setInterval(() => {
            if ((controller.desiredSize ?? 0) > 0) controller.enqueue(encode.encode(": keepalive\n\n"));
          }, 15_000);
        },
        pull() { call.resume(); },
        cancel() {
          finish(undefined, true);
          call.cancel();
        },
      }));
    });
    call.on("data", (data: Fields) => {
      if (ended || !output) return;
      try {
        const frame = eventFrame(jsonFields(data));
        if (frame) output.enqueue(encode.encode(frame));
        if ((output.desiredSize ?? 0) <= 0) call.pause();
      } catch (error) {
        finish(error);
        call.cancel();
      }
    });
    call.on("error", finish);
    call.on("end", () => finish());
    signal.addEventListener("abort", abort, { once: true });
    if (signal.aborted) abort();
  });
}
