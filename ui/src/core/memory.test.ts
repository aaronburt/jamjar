import { expect, test } from "vitest";
import {
  noteCall,
  noteRequestWords,
  usedWords,
  type Note,
  type NoteRequest,
} from "./memory";

const at = "2027-01-01T12:00:00Z";
const notes: Note[] = [{ id: 4, text: "Likes tea.", updated_at: at }];

function request(change: Partial<NoteRequest>): NoteRequest {
  return { id: 1, action: "add", text: "", created_at: at, ...change };
}

test("each change to memory has its own call", () => {
  expect(noteCall({ kind: "add", text: "a" })).toEqual([
    "POST",
    "/api/notes",
    { text: "a" },
  ]);
  expect(noteCall({ kind: "change", id: 4, text: "b" })).toEqual([
    "PUT",
    "/api/notes/4",
    { text: "b" },
  ]);
  expect(noteCall({ kind: "remove", id: 4 })).toEqual([
    "DELETE",
    "/api/notes/4",
  ]);
  expect(noteCall({ kind: "answer", id: 1, answer: "denied" })).toEqual([
    "POST",
    "/api/note-requests/1",
    { answer: "denied" },
  ]);
});

test("the room memory takes is given in kilobytes", () => {
  expect(usedWords({ used: 1946, most: 8192 })).toBe("1.9 of 8 KB");
});

test("a request shows the note it would leave, and what was there before", () => {
  expect(
    noteRequestWords(request({ text: "Likes jam." }), notes),
  ).toMatchObject({ question: "Remember this?", text: "Likes jam." });
  expect(
    noteRequestWords(
      request({ action: "change", note_id: 4, text: "Likes coffee." }),
      notes,
    ),
  ).toMatchObject({
    question: "Change this note?",
    text: "Likes coffee.",
    before: "Likes tea.",
  });
  expect(
    noteRequestWords(request({ action: "remove", note_id: 4 }), notes),
  ).toMatchObject({ question: "Forget this?", text: "Likes tea." });
});
