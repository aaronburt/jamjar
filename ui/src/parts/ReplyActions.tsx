import {
  ArrowsClockwiseIcon,
  CaretLeftIcon,
  CaretRightIcon,
  CheckIcon,
  CopyIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import type { ShownReply } from "../core/jobs";
import { copyReply } from "./copyReply";
import { IconButton } from "./IconButton";

const copiedShowsFor = 2000;

function CopyButton({ text, onFail }: { text: string; onFail: () => void }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) {
      return;
    }
    const timer = setTimeout(() => setCopied(false), copiedShowsFor);
    return () => clearTimeout(timer);
  }, [copied]);
  return (
    <>
      <IconButton
        name="Copy this reply"
        icon={copied ? CheckIcon : CopyIcon}
        type="button"
        quiet
        onPress={() => {
          void copyReply(text).then((done) => {
            setCopied(done);
            if (!done) {
              onFail();
            }
          });
        }}
      />
      <output className="sr-only">{copied ? "Copied" : ""}</output>
    </>
  );
}

interface ReplyActionsProps {
  text: string;
  reply?: ShownReply;
  held: boolean;
  onCopyFail: () => void;
  onRegenerate?: () => void;
  onShow: (reply: ShownReply, place: number) => void;
}

export function ReplyActions({
  text,
  reply,
  held,
  onCopyFail,
  onRegenerate,
  onShow,
}: ReplyActionsProps) {
  return (
    <div className="-ml-3 flex items-center">
      {text === "" ? null : <CopyButton text={text} onFail={onCopyFail} />}
      {onRegenerate ? (
        <IconButton
          name="Regenerate this reply"
          icon={ArrowsClockwiseIcon}
          type="button"
          quiet
          onPress={onRegenerate}
        />
      ) : null}
      {reply && reply.count > 1 ? (
        <>
          <IconButton
            name="Previous reply"
            icon={CaretLeftIcon}
            type="button"
            quiet
            held={held || reply.place === 1}
            onPress={() => onShow(reply, reply.place - 1)}
          />
          <output className="text-small text-ink-muted tabular-nums">
            <span aria-hidden="true">
              {reply.place} / {reply.count}
            </span>
            <span className="sr-only">
              Reply {reply.place} of {reply.count}
            </span>
          </output>
          <IconButton
            name="Next reply"
            icon={CaretRightIcon}
            type="button"
            quiet
            held={held || reply.place === reply.count}
            onPress={() => onShow(reply, reply.place + 1)}
          />
        </>
      ) : null}
    </div>
  );
}
