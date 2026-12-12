import type { Route } from "./router";
import { sparkline, throughput24h } from "./state";
import type { State } from "./types";

interface Props {
  routes: Route[];
  active: Route;
  state: State | null;
}

/** Left column: the screens with their counts, then the 24h sparkline. */
export function TreeNav({ routes, active, state }: Props) {
  return (
    <nav aria-label="Main" className="tree-nav">
      <span className="caption">colony/</span>
      {routes.map(
        (route) =>
          route.nav && (
            <NavItem
              key={route.path}
              nav={route.nav}
              active={route === active}
              state={state}
            />
          ),
      )}
      {state && (
        <>
          <span className="caption">throughput 24h</span>
          <span className="spark" aria-hidden="true">
            {sparkline(throughput24h(state, Date.now()))}
          </span>
        </>
      )}
    </nav>
  );
}

interface ItemProps {
  nav: NonNullable<Route["nav"]>;
  active: boolean;
  state: State | null;
}

const noCount = () => undefined;

function NavItem({ nav, active, state }: ItemProps) {
  const { useCount = noCount } = nav;
  const count = useCount(state);
  return (
    <a href={`#/${nav.label}`} aria-current={active ? "page" : undefined}>
      <span>
        <span aria-hidden="true">{active ? "▸ " : "  "}</span>
        {nav.label}
      </span>
      {count !== undefined && <span className="count">{count}</span>}
    </a>
  );
}
