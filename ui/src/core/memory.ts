export interface Note {
  id: number;
  text: string;
  job_id?: string;
  job_title?: string;
  chat_deleted?: boolean;
  updated_at: string;
}

export interface NoteRequest {
  id: number;
  action: "add" | "change" | "remove";
  note_id?: number;
  text: string;
  job_id?: string;
  job_title?: string;
  chat_deleted?: boolean;
  created_at: string;
}

export interface Memory {
  notes: Note[];
  waiting: NoteRequest[];
  used: number;
  most: number;
  longest: number;
}

export type NoteChange =
  | { kind: "add"; text: string }
  | { kind: "change"; id: number; text: string }
  | { kind: "remove"; id: number }
  | { kind: "answer"; id: number; answer: "allowed" | "denied" };

export const emptyMemory: Memory = {
  notes: [],
  waiting: [],
  used: 0,
  most: 0,
  longest: 0,
};

export function noteCall(
  change: NoteChange,
): ["POST" | "PUT" | "DELETE", string, object?] {
  switch (change.kind) {
    case "add":
      return ["POST", "/api/notes", { text: change.text }];
    case "change":
      return ["PUT", `/api/notes/${change.id}`, { text: change.text }];
    case "remove":
      return ["DELETE", `/api/notes/${change.id}`];
    case "answer":
      return [
        "POST",
        `/api/note-requests/${change.id}`,
        { answer: change.answer },
      ];
  }
}

export function usedWords({
  used,
  most,
}: Pick<Memory, "used" | "most">): string {
  return `${(used / 1024).toFixed(1)} of ${most / 1024} KB`;
}

interface ShownRequest {
  question: string;
  text: string;
  before?: string;
  allow: string;
  deny: string;
}

export function noteRequestWords(
  request: NoteRequest,
  notes: Note[],
): ShownRequest {
  const before = notes.find(({ id }) => id === request.note_id)?.text ?? "";
  switch (request.action) {
    case "add":
      return {
        question: "Remember this?",
        text: request.text,
        allow: "Remember this note",
        deny: "Don’t remember this note",
      };
    case "change":
      return {
        question: "Change this note?",
        text: request.text,
        before,
        allow: "Change this note",
        deny: "Keep this note as it was",
      };
    case "remove":
      return {
        question: "Forget this?",
        text: before,
        allow: "Forget this note",
        deny: "Keep this note",
      };
  }
}
