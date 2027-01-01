interface TextNode {
  type: string;
  value?: string;
  children?: TextNode[];
}

const lineBreakTag = /^<br\s*\/?>$/i;

function withBreaks(node: TextNode): TextNode[] {
  if (node.type === "html" && lineBreakTag.test(node.value?.trim() ?? "")) {
    return [{ type: "break" }];
  }
  if (node.type === "text" && node.value?.includes("\n")) {
    return node.value
      .split("\n")
      .flatMap((value, place) =>
        place === 0
          ? [{ type: "text", value }]
          : [{ type: "break" }, { type: "text", value }],
      );
  }
  if (node.children) {
    node.children = node.children.flatMap(withBreaks);
  }
  return [node];
}

export function keepLineBreaks() {
  return (tree: TextNode) => {
    withBreaks(tree);
  };
}

export function outsideAddress(address: string | undefined) {
  return address && /^(https?:\/\/|mailto:)/i.test(address)
    ? address
    : undefined;
}
