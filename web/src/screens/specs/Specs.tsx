import type { ScreenProps } from "../../app/router";
import { SpecList } from "./SpecList";
import { Studio } from "./Studio";
import "./specs.css";

/** The specs list, or the studio for the spec named in the URL. */
export function Specs({ params: { slug } }: ScreenProps) {
  return <div className="specs">{slug ? <Studio key={slug} slug={slug} /> : <SpecList />}</div>;
}
