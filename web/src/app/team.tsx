import { createContext, useContext, useState, type ReactNode } from "react";
import type { Me, Team } from "@/api/types";
import { store } from "@/lib/utils";

interface TeamCtx {
  me: Me;
  team: Team;
  setTeam: (id: string) => void;
}
const Ctx = createContext<TeamCtx | null>(null);

/** Picks the active team: last choice in this app, else the bot's active team, else the first. */
export function TeamProvider({ me, children }: { me: Me; children: ReactNode }) {
  const [chosen, setChosen] = useState(() => store.get("team"));
  const team = me.teams.find((t) => t.id === chosen) ?? me.teams.find((t) => t.id === me.activeTeam) ?? me.teams[0];
  const setTeam = (id: string) => {
    store.set("team", id);
    setChosen(id);
  };
  return <Ctx.Provider value={{ me, team, setTeam }}>{children}</Ctx.Provider>;
}

export function useTeam() {
  const v = useContext(Ctx);
  if (!v) throw new Error("useTeam outside TeamProvider");
  return v;
}
