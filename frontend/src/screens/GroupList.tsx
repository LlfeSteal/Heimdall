// Screen 1 — group list (SPEC §3.1, Amendment A.3/A.4).
import type { UseQueryResult } from "@tanstack/react-query";
import type {
  AppConfig,
  GroupCard,
  GroupTile,
  TeamBlocked,
} from "../api/types";
import { useBlocked, useGroups } from "../api/queries";
import { AppearanceSwitch } from "../components/AppearanceSwitch";
import {
  AppIcon,
  BurndownIcon,
  RefreshIcon,
  WarningIcon,
} from "../components/Icons";
import { S } from "../strings";

interface Props {
  config: UseQueryResult<AppConfig>;
  gen: number;
  onRefresh: () => void;
  onSelect: (group: GroupTile) => void;
}

export function GroupList({ config, gen, onRefresh, onSelect }: Props) {
  const groups = useGroups(gen);
  // Amendment D: the badges come after the list, from their own read (fail open: no badge).
  const blocked = useBlocked(gen);
  const retry = () => {
    if (config.isError) void config.refetch();
    onRefresh();
  };

  return (
    <div className="page">
      <header className="toolbar">
        <div className="toolbar-title">
          <AppIcon />
          <h1>{S.productTitle}</h1>
        </div>
        <div className="toolbar-actions">
          <AppearanceSwitch />
        </div>
      </header>
      <main className="content group-list">
        {config.isError || groups.isError ? (
          <section className="banner" role="alert">
            <WarningIcon size={20} className="banner-icon" />
            <div className="banner-body">
              <h2>{S.groupLoadingError}</h2>
              <p className="error-text">
                {(config.error ?? groups.error)?.message}
              </p>
            </div>
            <button type="button" onClick={retry}>
              {S.retry}
            </button>
          </section>
        ) : config.isPending || groups.isPending ? (
          <div className="card-grid" aria-busy="true">
            {[0, 1, 2].map((i) => (
              <div
                key={i}
                className="skeleton skeleton-card"
                data-testid="group-placeholder"
              />
            ))}
          </div>
        ) : (
          <Populated
            config={config.data}
            cards={groups.data}
            blocked={blocked.data?.teams}
            onRefresh={onRefresh}
            onSelect={onSelect}
          />
        )}
      </main>
    </div>
  );
}

interface PopulatedProps {
  config: AppConfig;
  cards: GroupCard[];
  /** The teams' blocked issues (Amendment D); undefined until read, or when the read failed. */
  blocked: TeamBlocked[] | undefined;
  onRefresh: () => void;
  onSelect: (group: GroupTile) => void;
}

function Populated({
  config,
  cards,
  blocked,
  onRefresh,
  onSelect,
}: PopulatedProps) {
  const { groupTerm: term, rootGroup: root } = config;
  const blockedOf = new Map(
    (blocked ?? []).map((team) => [team.fullPath, team]),
  );
  const refresh = (
    <button type="button" onClick={onRefresh}>
      <RefreshIcon size={15} />
      {S.refresh}
    </button>
  );

  if (cards.length === 0) {
    const body = S.noGroupBody(term, root);
    return (
      <section className="empty-state">
        <BurndownIcon size={40} strokeWidth={1.8} className="empty-icon" />
        <h2>{S.noGroupHeading(term)}</h2>
        <p>
          {body.before}
          <code>{body.code}</code>
          {body.after}
        </p>
        {refresh}
      </section>
    );
  }

  const guidance = S.groupGuidance(term, root);
  return (
    <>
      <div className="list-heading">
        {/* ledger #3: n counts the cards, not the groups. */}
        <h2>{S.availableGroups(term, cards.length)}</h2>
        {refresh}
      </div>
      <p className="muted">
        {guidance.before}
        <code>{guidance.code}</code>
        {guidance.after}
      </p>
      <div className="card-grid">
        {cards.map((card) => (
          <article
            key={card.fullPath}
            className="group-card"
            data-testid="group-card"
          >
            <button
              type="button"
              className="group-card-main"
              onClick={() => onSelect(card)}
            >
              <span className="category">{card.segment}</span>
              <span className="group-name">{card.name}</span>
              <span className="group-path">{card.fullPath}</span>
              <BlockedBadge team={blockedOf.get(card.fullPath)} />
            </button>
            {card.children.length > 0 && (
              <div className="tiles">
                {/* Tiles are siblings of the card button, so a tile click selects only that child. */}
                {card.children.map((tile) => (
                  <button
                    key={tile.fullPath}
                    type="button"
                    className="tile"
                    data-testid="group-tile"
                    onClick={() => onSelect(tile)}
                  >
                    <span className="tile-name">{tile.name}</span>
                    <span className="tile-segment">{tile.segment}</span>
                    <BlockedBadge team={blockedOf.get(tile.fullPath)} />
                  </button>
                ))}
              </div>
            )}
          </article>
        ))}
      </div>
    </>
  );
}

/** Amendment D: a red "N blocked" badge when the team's current sprint holds blocked issues; the help tag
 * lists them. Nothing otherwise. */
function BlockedBadge({ team }: { team: TeamBlocked | undefined }) {
  if (!team || team.blocked.length === 0) return null;
  return (
    <span
      className="blocked-badge"
      data-testid="blocked-badge"
      title={team.blocked.map((i) => `#${i.iid} ${i.title}`).join("\n")}
    >
      {S.blockedBadge(team.blocked.length)}
    </span>
  );
}
