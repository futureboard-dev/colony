import { useEvents } from "../../app/events";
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
