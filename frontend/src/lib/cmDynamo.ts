import { StreamLanguage } from "@codemirror/language";

// A small stream tokenizer for DynamoDB JSON. It highlights the ten type tags
// (S, N, B, BOOL, NULL, L, M, SS, NS, BS) distinctly from normal strings.
const TYPE_TAGS = new Set([
  "S",
  "N",
  "B",
  "BOOL",
  "NULL",
  "L",
  "M",
  "SS",
  "NS",
  "BS",
]);

interface State {}

export const dynamoStream = StreamLanguage.define<State>({
  name: "dynamodb-json",
  startState(): State {
    return {};
  },
  token(stream, state) {
    void state;
    const ch = stream.peek();
    if (ch === '"') {
      stream.next(); // opening quote
      let closed = false;
      while (!stream.eol()) {
        const c = stream.next();
        if (c === "\\") {
          if (!stream.eol()) stream.next(); // skip escaped char
          continue;
        }
        if (c === '"') {
          closed = true;
          break;
        }
      }
      const word = stream.current().slice(1, closed ? -1 : undefined);
      return TYPE_TAGS.has(word) ? "keyword" : "string";
    }
    if (ch !== undefined && /[0-9\-]/.test(ch)) {
      stream.next();
      stream.eatWhile(/[0-9eE+\-.]/);
      return "number";
    }
    if (ch !== undefined && /[{}[\],:]/.test(ch)) {
      stream.next();
      return "punctuation";
    }
    if (ch !== undefined && /\s/.test(ch)) {
      stream.eatWhile(/\s/);
      return null;
    }
    if (ch === undefined) {
      stream.next();
      return null;
    }
    stream.next();
    stream.eatWhile(/[^\s"{}[\],:]/);
    return "invalid";
  },
});
