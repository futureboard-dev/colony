import { useEvents } from "../../app/events";
import { LoopControls } from "../running/LoopControls";
import { AgentLanes } from "./AgentLanes";
import { Hive } from "./Hive";
import { LogTail } from "./LogTail";
import { NeedsYou } from "./NeedsYou";
import { Prompt } from "./Prompt";
import "./inbox.css";

/** Home screen: what needs the user, and what the agents are doing. */
export function Inbox() {
  const { state } = useEvents();
  return (
    <div className="inbox">
      {/* Without a key for stop: s skips a card, and a second s would stop the loop. */}
      {state && <LoopControls state={state} stopKey={false} />}
      {state && (
        <div className="top">
          <NeedsYou state={state} />
          <Hive state={state} />
        </div>
      )}
      <AgentLanes state={state} />
      <div className="bottom">
        <LogTail />
        <Prompt />
      </div>
    </div>
  );
}
