const appTimeZone = "Asia/Tokyo";
const japanDateFormatter = new Intl.DateTimeFormat("en-US", {
  timeZone: appTimeZone, year: "numeric", month: "2-digit", day: "2-digit",
});
const gameTimeFormatter = new Intl.DateTimeFormat("ja-JP", {
  timeZone: appTimeZone, hour: "2-digit", minute: "2-digit",
});
const gameDateTimeFormatter = new Intl.DateTimeFormat("ja-JP", {
  timeZone: appTimeZone, year: "numeric", month: "2-digit", day: "2-digit",
  hour: "2-digit", minute: "2-digit",
});

function japanDate(date = new Date()) {
  const parts = japanDateFormatter.formatToParts(date);
  const value = type => parts.find(part => part.type === type).value;
  return `${value("year")}-${value("month")}-${value("day")}`;
}

const sessionSelect = document.querySelector("#session-select");
const newSessionButton = document.querySelector("#new-session-button");
const editSessionButton = document.querySelector("#edit-session-button");
const deleteSessionButton = document.querySelector("#delete-session-button");
const sessionActionMessage = document.querySelector("#session-action-message");
const sessionListMessage = document.querySelector("#session-list-message");
const importButton = document.querySelector("#import-button");
const importFile = document.querySelector("#import-file");
const importDialog = document.querySelector("#import-dialog");
const importSummary = document.querySelector("#import-summary");
const backupMessage = document.querySelector("#backup-message");
const sessionActions = document.querySelector("#session-actions");
const scorePanel = document.querySelector("#score-panel");
const scorePanelMode = document.querySelector("#score-panel-mode");
const scorePanelTitle = document.querySelector("#score-panel-title");
const historyPanel = document.querySelector("#history-panel");
const scoreForm = document.querySelector("#score-form");
const scoreControls = document.querySelector("#score-controls");
const scoreInputs = document.querySelector("#score-inputs");
const playerCatalog = new Map();
const duplicatePlayerNames = new Set();
const scoreTotal = document.querySelector("#score-total");
const gameTypeHint = document.querySelector("#game-type-hint");
const formMessage = document.querySelector("#form-message");
const gamesContainer = document.querySelector("#games");
const historyActionMessage = document.querySelector("#history-action-message");
const historyLoadMessage = document.querySelector("#history-load-message");
const retryHistoryButton = document.querySelector("#retry-history-button");
const historyViewButtons = document.querySelectorAll("[data-history-view]");
const tableOrderButton = document.querySelector("#table-order-button");
const dialog = document.querySelector("#session-dialog");
const sessionForm = document.querySelector("#session-form");
const sessionNameInput = document.querySelector("#session-name");
const sessionDateInput = document.querySelector("#session-date");
const sessionMessage = document.querySelector("#session-message");
const saveSessionButton = document.querySelector("#save-session-button");
const closeDialogButton = document.querySelector("#close-dialog");
const saveGameButton = document.querySelector("#save-game-button");
const copyLatestGameButton = document.querySelector("#copy-latest-game");
const cancelGameEditButton = document.querySelector("#cancel-game-edit");
const ruleCitationSelect = document.querySelector("#rule-citation-select");
const ruleRepository = "tkmbr/mahjong-rule";
const ruleCitations = new Map();
let currentSessions = [];
let currentGames = [];
let editingGameID = null;
let editingSessionID = null;
let draftBeforeEdit = null;
let editingGameVersion = null;
let editingSessionVersion = null;
let refreshing = false;
let refreshGeneration = 0;
let ruleCitationBeforeEdit = null;
let mutationInProgress = false;
let sessionsRequest = 0;
let gamesRequest = null;
const savedHistoryView = localStorage.getItem("history-view");
let historyView = ["tiles", "table", "chart"].includes(savedHistoryView) ? savedHistoryView : "tiles";
let tableOrder = localStorage.getItem("table-order") === "desc" ? "desc" : "asc";

for (let index = 0; index < 4; index += 1) {
  scoreInputs.insertAdjacentHTML("beforeend", `
    <div class="score-entry">
      <div class="player-fields">
        <label for="identity-${index}">プレイヤー ${index + 1}</label>
        <select id="identity-${index}" name="identity-${index}" aria-label="プレイヤー ${index + 1} の選択"><option value="">新しいプレイヤー</option></select>
        <input name="player-${index}" autocomplete="off" placeholder="名前" aria-label="プレイヤー ${index + 1}の表示名">
      </div>
      <div class="score-field">
        <span>スコア</span>
        <input id="score-${index}" name="score-${index}" type="number" inputmode="numeric" required value="0" aria-label="プレイヤー ${index + 1}の1000点単位のスコア">
        <div class="score-adjustments">
          <button type="button" data-score-index="${index}" data-score-delta="-10" aria-controls="score-${index}" aria-label="プレイヤー ${index + 1}のスコアを10減らす">−10</button>
          <button type="button" data-score-index="${index}" aria-controls="score-${index}" aria-label="プレイヤー ${index + 1}のスコアのプラスとマイナスを切り替える">±</button>
          <button type="button" data-score-index="${index}" data-score-delta="10" aria-controls="score-${index}" aria-label="プレイヤー ${index + 1}のスコアを10増やす">+10</button>
        </div>
      </div>
    </div>
  `);
}

const scoreFields = [...scoreInputs.querySelectorAll('input[name^="score-"]')];

addRuleCitationOption({
  revision: "8baf4cb3b3861d89badfd53424a6d5cce73e904e",
  path: "5等サンマ/rule.pdf",
  title: "5等サンマ",
});

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {"Content-Type": "application/json", ...options.headers},
  }).catch(error => {
    if (error.name === "AbortError") throw error;
    throw new Error("通信に失敗しました。接続を確認してください。");
  });
  if (response.status === 204) return null;
  const body = await response.json().catch(() => {
    throw new Error("サーバーからの応答を読み取れませんでした。");
  });
  if (!response.ok) {
    const error = new Error(body?.error || "通信に失敗しました。");
    error.status = response.status;
    throw error;
  }
  return body;
}

function showMessage(element, message, isError = false) {
  element.textContent = message;
  element.hidden = !message;
  element.classList.toggle("is-error", isError);
}

function updateControls() {
  const loadingHistory = gamesRequest !== null;
  const historyBusy = loadingHistory || mutationInProgress;
  for (const control of [sessionSelect, newSessionButton, editSessionButton, deleteSessionButton,
    sessionNameInput, sessionDateInput, saveSessionButton, closeDialogButton, importButton, scoreControls,
    ruleCitationSelect]) {
    control.disabled = mutationInProgress;
  }
  for (const button of [tableOrderButton, ...historyViewButtons,
    ...gamesContainer.querySelectorAll("[data-edit-game], [data-delete-game]")]) {
    button.disabled = historyBusy || !retryHistoryButton.hidden;
  }
  retryHistoryButton.disabled = historyBusy;
  const sessionExists = currentSessions.some(session => String(session.id) === sessionSelect.value);
  saveGameButton.disabled = historyBusy || !sessionExists;
  copyLatestGameButton.disabled = historyBusy || editingGameID !== null || currentGames.length === 0;
}

async function runMutation(message, pendingText, operation) {
  if (mutationInProgress) return;
  refreshGeneration++;
  mutationInProgress = true;
  updateControls();
  showMessage(message, pendingText);
  try {
    await operation();
  } catch (error) {
    if (error.status === 409) {
      await loadSessions(sessionSelect.value, true);
      if (sessionSelect.value) await loadGames();
    }
    showMessage(message, error.message, true);
  } finally {
    mutationInProgress = false;
    updateControls();
  }
}

async function loadSessions(selectedID = sessionSelect.value, keepDeleted = false) {
  const request = ++sessionsRequest;
  showMessage(sessionListMessage, "");
  try {
    const sessions = await api("/api/sessions");
    if (request !== sessionsRequest) return;
    currentSessions = sessions;
    updateSessionOptions(selectedID, keepDeleted);
  } catch (error) {
    if (request !== sessionsRequest) return;
    showMessage(sessionListMessage, `対局日の一覧を読み込めませんでした。${error.message} ページを開き直して再読み込みできます。`, true);
  }
}

function updateSessionOptions(selectedID, keepDeleted = false) {
  const previousID = sessionSelect.value;
  sessionSelect.innerHTML = '<option value="">対局日を選択してください</option>';
  for (const session of currentSessions) {
    const option = document.createElement("option");
    option.value = session.id;
    option.textContent = `${session.name}（${session.playedAt.slice(0, 10)}）`;
    sessionSelect.append(option);
  }
  const nextID = String(selectedID);
  if (keepDeleted && nextID && !currentSessions.some(session => String(session.id) === nextID)) {
    sessionSelect.add(new Option("削除された対局日", nextID));
  }
  sessionSelect.value = nextID;
  if (sessionSelect.selectedIndex < 0) sessionSelect.value = "";
  if (sessionSelect.value !== previousID) selectSession();
}

function selectSession() {
  refreshGeneration++;
  gamesRequest?.abort();
  gamesRequest = null;
  clearHistory();
  showMessage(historyActionMessage, "");
  showMessage(historyLoadMessage, "");
  retryHistoryButton.hidden = true;
  const active = Boolean(sessionSelect.value);
  scorePanel.hidden = !active;
  historyPanel.hidden = !active;
  sessionActions.hidden = !active;
  cancelGameEdit(false);
  if (active) loadGames();
}

function clearHistory() {
  currentGames = [];
  gamesContainer.replaceChildren();
}

async function loadGames() {
  refreshGeneration++;
  const sessionID = sessionSelect.value;
  if (!sessionID) return;
  gamesRequest?.abort();
  const request = new AbortController();
  gamesRequest = request;
  showMessage(historyLoadMessage, "履歴を読み込み中…");
  retryHistoryButton.hidden = true;
  updateControls();

  try {
    const games = await api(`/api/sessions/${sessionID}/games`, {signal: request.signal});
    if (gamesRequest !== request) return;
    applyGames(games);
    showMessage(historyLoadMessage, "");
  } catch (error) {
    if (gamesRequest !== request) return;
    showMessage(historyLoadMessage, `履歴を読み込めませんでした。${error.message}`, true);
    retryHistoryButton.hidden = false;
  } finally {
    if (gamesRequest === request) {
      gamesRequest = null;
      updateControls();
    }
  }
}

function applyGames(games) {
  currentGames = games;
  for (const game of games) addRuleCitationOption(game.ruleCitation);
  renderGames();
  if (editingGameID !== null && games.find(game => game.id === editingGameID)?.version !== editingGameVersion) {
    showMessage(formMessage, "この半荘は別の端末で変更または削除されました。入力内容と履歴を確認し、編集を開き直してください。", true);
  }
}

function playerLabel(id, fallback) {
  const name = playerCatalog.get(id) ?? fallback;
  return duplicatePlayerNames.has(name) ? `${name}（${id.slice(0, 8)}）` : name;
}

function applyPlayers(players) {
  playerCatalog.clear();
  duplicatePlayerNames.clear();
  const names = new Set();
  for (const player of players) {
    playerCatalog.set(player.id, player.name);
    if (names.has(player.name)) duplicatePlayerNames.add(player.name);
    names.add(player.name);
  }
  for (const select of scoreForm.querySelectorAll('select[name^="identity-"]')) {
    const selected = select.value;
    const selectedLabel = select.selectedOptions[0]?.text;
    select.replaceChildren(new Option("新しいプレイヤー", ""));
    for (const player of players) select.add(new Option(playerLabel(player.id, player.name), player.id));
    if (selected && !playerCatalog.has(selected)) select.add(new Option(selectedLabel, selected));
    select.value = selected;
  }
}

function readDraft() {
  return Array.from({length: 4}, (_, i) => ({
    playerId: scoreForm.elements[`identity-${i}`].value,
    playerName: scoreForm.elements[`player-${i}`].value,
    score: scoreForm.elements[`score-${i}`].value,
  }));
}

function writeDraft(results) {
  for (let i = 0; i < 4; i++) {
    const row = results[i];
    const select = scoreForm.elements[`identity-${i}`];
    if (row?.playerId && !Array.from(select.options).some(option => option.value === row.playerId)) {
      select.add(new Option(row.playerName, row.playerId));
    }
    select.value = row?.playerId || "";
    scoreForm.elements[`player-${i}`].value = row?.playerName ?? "";
    scoreForm.elements[`score-${i}`].value = row?.score ?? "0";
  }
  updateTotal();
}

scoreForm.addEventListener("change", event => {
  if (!event.target.name?.startsWith("identity-")) return;
  const i = event.target.name.slice("identity-".length);
  scoreForm.elements[`player-${i}`].value = event.target.value
    ? (playerCatalog.get(event.target.value) ?? event.target.selectedOptions[0].text) : "";
  updateTotal();
});

function renderGames() {
  updateHistoryViewButtons();
  if (currentGames.length === 0) {
    gamesContainer.className = "games";
    gamesContainer.innerHTML = '<p class="empty-state">まだ半荘が記録されていません。</p>';
    return;
  }

  if (historyView === "table") {
    renderGamesTable();
    return;
  }
  if (historyView === "chart") {
    renderGamesChart();
    return;
  }

  gamesContainer.className = "games";
  gamesContainer.innerHTML = renderScoreSummary() + currentGames.map((game, gameIndex) => `
    <article class="game-card">
      <div class="game-card-heading">
        <h3>${gameIndex + 1}回戦</h3>
        <div class="game-card-meta">
          ${renderRuleCitation(game.ruleCitation)}
          ${renderGameTime(game.createdAt)}
        </div>
      </div>
      <table>
        <thead><tr><th>プレイヤー</th><th>スコア（千点）</th></tr></thead>
        <tbody>${game.results.map(result => `
          <tr>
            <td>${escapeHTML(result.playerName)}</td>
            <td><span class="score-value score-rank-${getScoreRank(game, result.score)}">${result.score.toLocaleString()}</span></td>
          </tr>`).join("")}
        </tbody>
      </table>
      <div class="game-card-actions">
        <button class="text-button" type="button" data-edit-game="${game.id}">編集</button>
        <button class="danger-button" type="button" data-delete-game="${game.id}">削除</button>
      </div>
    </article>`).join("");
}

function getScoreRank(game, score) {
  const distinctScores = [...new Set(game.results.map(result => result.score))]
    .sort((left, right) => right - left);
  const rank = distinctScores.indexOf(score) + 1;
  return rank <= 2 ? rank : 0;
}
function renderScoreSummary() {
  const totals = getPlayerTotals().sort((left, right) => right.total - left.total);
  return `
    <section class="score-summary" aria-labelledby="score-summary-title">
      <div class="score-summary-heading">
        <div>
          <p class="eyebrow">TOTAL SCORE</p>
          <h3 id="score-summary-title">合計得点</h3>
        </div>
        <span>単位：千点</span>
      </div>
      <div class="score-summary-list">
        ${totals.map((player, index) => `
          <article class="score-summary-player">
            <span class="rank-badge">${index + 1}</span>
            <span class="score-summary-name">${escapeHTML(player.name)}</span>
            <strong class="${player.total < 0 ? "negative-score" : ""}">${formatScore(player.total)}</strong>
          </article>`).join("")}
      </div>
    </section>`;
}

function getPlayerTotals() {
  const totals = new Map();
  for (const game of currentGames) {
    for (const result of game.results) {
      totals.set(result.playerId, (totals.get(result.playerId) ?? 0) + result.score);
    }
  }
  return [...totals].map(([id, total]) => ({name: displayName(id), total}));
}

function formatScore(score) {
  return `${score > 0 ? "+" : ""}${score.toLocaleString()}`;
}
function renderGameTime(createdAt) {
  const date = new Date(createdAt);
  if (Number.isNaN(date.getTime())) return '<span class="game-time">—</span>';

  const time = gameTimeFormatter.format(date);
  const fullDate = gameDateTimeFormatter.format(date);
  return `<time class="game-time" datetime="${escapeHTML(createdAt)}" title="${escapeHTML(fullDate)}">${time}</time>`;
}
function ruleCitationKey(citation) {
  return citation ? `${citation.revision}:${citation.path}` : "";
}

function addRuleCitationOption(citation) {
  const key = ruleCitationKey(citation);
  if (!key || ruleCitations.has(key)) return key;
  ruleCitations.set(key, citation);
  const option = document.createElement("option");
  option.value = key;
  option.textContent = citation.title;
  ruleCitationSelect.append(option);
  return key;
}

function renderRuleCitation(citation, empty = "") {
  if (!citation) return empty;
  const encodedPath = citation.path.split("/").map(encodeURIComponent).join("/");
  const url = `https://github.com/${ruleRepository}/blob/${encodeURIComponent(citation.revision)}/${encodedPath}`;
  return `<a class="rule-citation" href="${escapeHTML(url)}" target="_blank" rel="noopener">${escapeHTML(citation.title)}</a>`;
}

function displayName(id) {
  if (playerCatalog.has(id)) return playerLabel(id, playerCatalog.get(id));
  for (const game of currentGames) {
    const result = game.results.find(item => item.playerId === id);
    if (result) return playerLabel(id, result.playerName);
  }
  return "";
}

function gamePlayerIDs() {
  return [...new Set(currentGames.flatMap(game => game.results.map(result => result.playerId)))];
}

function renderGamesTable() {
  const playerIDs = gamePlayerIDs();

  const gamesWithRound = currentGames.map((game, index) => ({game, round: index + 1}));
  if (tableOrder === "desc") gamesWithRound.reverse();
  gamesContainer.className = "games-table-wrap";
  gamesContainer.innerHTML = `
    <table class="games-table">
      <thead>
        <tr>
          <th scope="col">回戦</th>
          ${playerIDs.map(id => `<th scope="col">${escapeHTML(displayName(id))}</th>`).join("")}
          <th scope="col">記録時刻</th>
          <th scope="col">ルール</th>
          <th scope="col"><span class="visually-hidden">操作</span></th>
        </tr>
      </thead>
      <tbody>
        ${gamesWithRound.map(({game, round}) => {
          const scores = new Map(game.results.map(result => [result.playerId, result.score]));
          return `
            <tr>
              <th scope="row">${round}回戦</th>
              ${playerIDs.map(id => {
                const score = scores.get(id);
                return `<td>${score === undefined ? "—" : `<span class="score-value score-rank-${getScoreRank(game, score)}">${score.toLocaleString()}</span>`}</td>`;
              }).join("")}
              <td>${renderGameTime(game.createdAt)}</td>
              <td>${renderRuleCitation(game.ruleCitation, "—")}</td>
              <td class="actions-cell">
                <button class="text-button" type="button" data-edit-game="${game.id}">編集</button>
                <button class="danger-button" type="button" data-delete-game="${game.id}">削除</button>
              </td>
            </tr>`;
        }).join("")}
      </tbody>
      <tfoot>
        <tr>
          <th scope="row">合計得点</th>
          ${playerIDs.map(id => {
            const total = currentGames.reduce((sum, game) => {
              const result = game.results.find(item => item.playerId === id);
              return sum + (result?.score ?? 0);
            }, 0);
            return `<td>${formatScore(total)}</td>`;
          }).join("")}
          <td></td>
          <td></td>
          <td></td>
        </tr>
      </tfoot>
    </table>
    <p class="table-unit">単位：千点</p>`;
}

function renderGamesChart() {
  const playerIDs = gamePlayerIDs();

  const totals = new Map(playerIDs.map(id => [id, 0]));
  const series = new Map(playerIDs.map(id => [id, [0]]));
  for (const game of currentGames) {
    for (const result of game.results) {
      totals.set(result.playerId, totals.get(result.playerId) + result.score);
    }
    for (const id of playerIDs) series.get(id).push(totals.get(id));
  }

  const width = 920;
  const height = 430;
  const padding = {top: 28, right: 32, bottom: 54, left: 66};
  const plotWidth = width - padding.left - padding.right;
  const plotHeight = height - padding.top - padding.bottom;
  const allScores = [...series.values()].flat();
  const scoreMin = Math.min(0, ...allScores);
  const scoreMax = Math.max(0, ...allScores);
  const tickStep = getChartTickStep(scoreMax - scoreMin);
  const yMin = Math.floor(scoreMin / tickStep) * tickStep;
  const yMax = Math.ceil(scoreMax / tickStep) * tickStep || tickStep;
  const x = round => padding.left + (round / currentGames.length) * plotWidth;
  const y = score => padding.top + ((yMax - score) / (yMax - yMin)) * plotHeight;
  const colors = ["#17613f", "#d97706", "#2563a8", "#b33b5c", "#7656a8", "#008b8b", "#8a5a2b", "#59645e"];
  const yTicks = [];
  for (let value = yMin; value <= yMax; value += tickStep) yTicks.push(value);

  gamesContainer.className = "score-chart";
  gamesContainer.innerHTML = `
    <div class="score-chart-heading">
      <div>
        <p class="eyebrow">SCORE TREND</p>
        <h3>累積得点の推移</h3>
      </div>
      <span>単位：千点</span>
    </div>
    <div class="score-chart-legend">
      ${playerIDs.map((id, index) => `
        <span class="chart-legend-item">
          <i style="--series-color: ${colors[index % colors.length]}"></i>
          ${escapeHTML(displayName(id))}
          <strong class="${totals.get(id) < 0 ? "negative-score" : ""}">${formatScore(totals.get(id))}</strong>
        </span>`).join("")}
    </div>
    <div class="score-chart-scroll">
      <svg class="score-chart-svg" viewBox="0 0 ${width} ${height}" role="img" aria-labelledby="score-chart-title score-chart-description">
        <title id="score-chart-title">各プレイヤーの累積得点推移</title>
        <desc id="score-chart-description">開始時点を0として、各回戦終了後の累積得点を折れ線で表示しています。</desc>
        ${yTicks.map(value => `
          <line class="chart-grid-line ${value === 0 ? "chart-zero-line" : ""}" x1="${padding.left}" y1="${y(value)}" x2="${width - padding.right}" y2="${y(value)}"></line>
          <text class="chart-axis-label" x="${padding.left - 12}" y="${y(value) + 4}" text-anchor="end">${formatScore(value)}</text>`).join("")}
        ${Array.from({length: currentGames.length + 1}, (_, round) => `
          <line class="chart-x-tick" x1="${x(round)}" y1="${height - padding.bottom}" x2="${x(round)}" y2="${height - padding.bottom + 6}"></line>
          <text class="chart-axis-label" x="${x(round)}" y="${height - padding.bottom + 24}" text-anchor="middle">${round === 0 ? "開始" : `${round}回`}</text>`).join("")}
        ${playerIDs.map((id, index) => {
          const color = colors[index % colors.length];
          const points = series.get(id);
          const path = points.map((score, round) => `${round === 0 ? "M" : "L"} ${x(round)} ${y(score)}`).join(" ");
          return `
            <path class="chart-series-line" d="${path}" stroke="${color}"></path>
            ${points.map((score, round) => `
              <circle class="chart-series-point" cx="${x(round)}" cy="${y(score)}" r="4" fill="${color}">
                <title>${escapeHTML(displayName(id))}：${round === 0 ? "開始" : `${round}回戦`} ${formatScore(score)}</title>
              </circle>`).join("")}`;
        }).join("")}
      </svg>
    </div>`;
}

function getChartTickStep(range) {
  if (range <= 0) return 10;
  const roughStep = range / 5;
  const magnitude = 10 ** Math.floor(Math.log10(roughStep));
  const normalized = roughStep / magnitude;
  const nice = normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10;
  return nice * magnitude;
}

function updateHistoryViewButtons() {
  for (const button of historyViewButtons) {
    const active = button.dataset.historyView === historyView;
    button.classList.toggle("is-active", active);
    button.setAttribute("aria-pressed", String(active));
  }
  tableOrderButton.hidden = historyView !== "table";
  tableOrderButton.textContent = tableOrder === "asc" ? "新しい順にする" : "古い順にする";
}

for (const button of historyViewButtons) {
  button.addEventListener("click", () => {
    historyView = button.dataset.historyView;
    localStorage.setItem("history-view", historyView);
    renderGames();
  });
}
tableOrderButton.addEventListener("click", () => {
  tableOrder = tableOrder === "asc" ? "desc" : "asc";
  localStorage.setItem("table-order", tableOrder);
  renderGames();
});
function updateTotal() {
  const total = scoreFields.reduce((sum, input) => sum + Number(input.value || 0), 0);
  const playerCount = Array.from({length: 4}, (_, index) =>
    scoreForm.elements[`player-${index}`].value.trim()
  ).filter(Boolean).length;
  const blankPlayerHasScore = Array.from({length: 4}, (_, index) =>
    !scoreForm.elements[`player-${index}`].value.trim()
      && Number(scoreForm.elements[`score-${index}`].value || 0) !== 0
  ).some(Boolean);
  scoreTotal.textContent = `合計 ${total.toLocaleString()}（千点）`;
  scoreTotal.classList.toggle("warning", total !== 0);
  if (blankPlayerHasScore) {
    gameTypeHint.textContent = "名前が空欄のスコアがあります";
    gameTypeHint.classList.add("warning");
  } else if (playerCount === 3) {
    gameTypeHint.textContent = "3人麻雀として保存";
    gameTypeHint.classList.remove("warning");
  } else if (playerCount === 4) {
    gameTypeHint.textContent = "4人麻雀として保存";
    gameTypeHint.classList.remove("warning");
  } else {
    gameTypeHint.textContent = "3人または4人の名前を入力";
    gameTypeHint.classList.add("warning");
  }
}

scoreForm.addEventListener("input", updateTotal);
scoreInputs.addEventListener("pointerup", event => {
  if (event.pointerType !== "touch" || !event.target.matches('input[name^="score-"]')) return;
  const input = event.target;
  setTimeout(() => input.select(), 0);
});
scoreForm.addEventListener("keydown", event => {
  if (event.key !== "Enter" || event.isComposing || event.altKey || event.ctrlKey || event.metaKey) return;
  if (event.repeat && event.target === saveGameButton) event.preventDefault();
  const currentIndex = scoreFields.indexOf(event.target);
  if (currentIndex === -1) return;
  event.preventDefault();
  if (event.repeat) return;
  const nextIndex = currentIndex + (event.shiftKey ? -1 : 1);
  const nextInput = scoreFields[nextIndex];
  if (nextInput) {
    nextInput.focus();
    nextInput.select();
  } else if (!event.shiftKey) {
    saveGameButton.focus();
  }
});
scoreInputs.addEventListener("click", event => {
  const button = event.target.closest("[data-score-index]");
  if (!button || mutationInProgress) return;
  const input = scoreFields[Number(button.dataset.scoreIndex)];
  const score = Number(input.value || 0);
  const delta = button.dataset.scoreDelta;
  input.value = String(delta === undefined ? -score : score + Number(delta));
  updateTotal();
});
copyLatestGameButton.addEventListener("click", () => {
  const latestGame = currentGames.at(-1);
  if (copyLatestGameButton.disabled || !latestGame) return;
  writeDraft(latestGame.results);
  ruleCitationSelect.value = addRuleCitationOption(latestGame.ruleCitation);
  showMessage(formMessage, "最新の半荘結果をコピーしました。");
  updateTotal();
  const firstScoreInput = scoreForm.elements["score-0"];
  firstScoreInput.focus();
  firstScoreInput.select();
});
scoreForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (saveGameButton.disabled || !sessionSelect.value) return;
  const wasEditing = editingGameID !== null;
  const draft = readDraft();
  const results = draft.map(row => ({...row, score: Number(row.score)}));
  const ruleCitation = ruleCitations.get(ruleCitationSelect.value) ?? null;
  const path = wasEditing
    ? `/api/sessions/${sessionSelect.value}/games/${editingGameID}`
    : `/api/sessions/${sessionSelect.value}/games`;
  await runMutation(formMessage, wasEditing ? "更新中…" : "保存中…", async () => {
    const storageKey = `mahjong-pending-create-${sessionSelect.value}`;
    const signature = JSON.stringify({ruleCitation, results});
    const previous = !wasEditing && sessionStorage.getItem(storageKey);
    const pending = previous ? JSON.parse(previous) : null;
    if (pending && pending.signature !== signature &&
        !confirm("前回の保存結果が未確認です。前回の入力を再送して結果を確認しますか？ 現在の入力内容は残ります。")) return;

    const headers = {};
    let body;
    if (pending) {
      body = pending.body;
      headers["Idempotency-Key"] = pending.id;
    } else {
      // Allocate separate identities even when two new players share a display name.
      const seats = results.map(row => row.playerName.trim() && !row.playerId
        ? {...row, playerId: crypto.randomUUID()} : row);
      body = JSON.stringify({ruleCitation, results: seats});
      if (wasEditing) {
        headers["X-Record-Version"] = String(editingGameVersion);
      } else {
        const id = crypto.randomUUID();
        headers["Idempotency-Key"] = id;
        sessionStorage.setItem(storageKey, JSON.stringify({id, signature, body}));
      }
    }
    let saved;
    try {
      saved = await api(path, {method: wasEditing ? "PUT" : "POST", headers, body});
    } catch (error) {
      if (!wasEditing && (error.status === 400 || error.status === 409)) sessionStorage.removeItem(storageKey);
      throw error;
    }
    if (wasEditing) {
      cancelGameEdit();
    } else {
      sessionStorage.removeItem(storageKey);
      if (pending && pending.signature !== signature) {
        await loadGames();
        showMessage(formMessage, "前回送信した半荘の保存を確認しました。現在の入力内容を残しました。履歴を確認してください。");
        return;
      }
      const usedSlots = draft.filter(row => row.playerName.trim());
      saved.results.forEach((result, i) => {
        usedSlots[i].playerId = result.playerId;
      });
      writeDraft(draft.map(row => ({...row, score: 0})));
    }
    showMessage(formMessage, wasEditing ? "更新しました。" : "保存しました。");
    await loadGames();
  });
});

function startGameEdit(gameID) {
  const game = currentGames.find(item => item.id === gameID);
  if (!game) return;
  if (editingGameID === null) {
    draftBeforeEdit = readDraft();
    ruleCitationBeforeEdit = ruleCitationSelect.value;
  }
  editingGameID = gameID;
  editingGameVersion = game.version;
  scorePanel.classList.add("is-editing");
  scorePanelMode.textContent = "EDITING";
  scorePanelTitle.textContent = "半荘結果を編集中";
  writeDraft(game.results);
  ruleCitationSelect.value = addRuleCitationOption(game.ruleCitation);
  saveGameButton.textContent = "変更を保存";
  cancelGameEditButton.hidden = false;
  updateControls();
  showMessage(formMessage, "");
  updateTotal();
  scorePanel.scrollIntoView({behavior: "smooth", block: "start"});
}

function cancelGameEdit(restoreDraft = true) {
  const draft = restoreDraft ? draftBeforeEdit : null;
  editingGameID = null;
  draftBeforeEdit = null;
  editingGameVersion = null;
  scorePanel.classList.remove("is-editing");
  scorePanelMode.textContent = "NEW GAME";
  scorePanelTitle.textContent = "半荘結果を入力";
  saveGameButton.textContent = "半荘を保存";
  cancelGameEditButton.hidden = true;
  writeDraft(draft ?? []);
  ruleCitationSelect.value = restoreDraft ? ruleCitationBeforeEdit ?? "" : "";
  ruleCitationBeforeEdit = null;
  showMessage(formMessage, "");
  updateTotal();
  updateControls();
}

cancelGameEditButton.addEventListener("click", () => cancelGameEdit());
retryHistoryButton.addEventListener("click", () => loadGames());
gamesContainer.addEventListener("click", async event => {
  if (mutationInProgress || gamesRequest) return;
  const editButton = event.target.closest("[data-edit-game]");
  if (editButton) {
    startGameEdit(Number(editButton.dataset.editGame));
    return;
  }
  const deleteButton = event.target.closest("[data-delete-game]");
  if (!deleteButton) return;
  const gameID = Number(deleteButton.dataset.deleteGame);
  const version = currentGames.find(game => game.id === gameID).version;
  if (!confirm("この半荘結果を削除しますか？")) return;
  await runMutation(historyActionMessage, "削除中…", async () => {
    await api(`/api/sessions/${sessionSelect.value}/games/${gameID}`, {method: "DELETE", headers: {"X-Record-Version": String(version)}});
    if (editingGameID === gameID) cancelGameEdit();
    showMessage(historyActionMessage, "半荘を削除しました。");
    await loadGames();
  });
});

newSessionButton.addEventListener("click", () => {
  editingSessionID = null;
  sessionForm.reset();
  document.querySelector("#session-dialog-title").textContent = "対局日を作成";
  saveSessionButton.textContent = "作成する";
  sessionDateInput.value = japanDate();
  showMessage(sessionMessage, "");
  dialog.showModal();
});

importButton.addEventListener("click", () => {
  importFile.value = "";
  importFile.click();
});

importFile.addEventListener("change", async () => {
  const file = importFile.files[0];
  if (!file) return;
  await runMutation(backupMessage, "バックアップを確認中…", async () => {
    const counts = await readBackupCounts(file);
    importSummary.textContent = `${file.name}から対局日 ${counts.sessions}件、半荘結果 ${counts.games}件を追加します。`;
    importDialog.returnValue = "";
    const closed = new Promise(resolve => importDialog.addEventListener("close", resolve, {once: true}));
    importDialog.showModal();
    await closed;
    if (importDialog.returnValue !== "import") {
      showMessage(backupMessage, "");
      return;
    }

    showMessage(backupMessage, "インポートしています…");
    const result = await api("/api/import", {
      method: "POST",
      body: file,
    });
    showMessage(backupMessage, `対局日 ${result.sessions}件、半荘結果 ${result.games}件を追加しました。`);
    await loadSessions();
  });
});

async function readBackupCounts(file) {
  if (file.size > 10 * 1024 * 1024) {
    throw new Error("10 MiB以下のバックアップを選んでください。");
  }
  const backup = await file.text().then(JSON.parse).catch(() => {
    throw new Error("バックアップファイルを読み込めませんでした。");
  });
  if (backup?.format !== "mahjong-score") {
    throw new Error("Mahjong Scoreのバックアップファイルを選んでください。");
  }
  if (![2, 3].includes(backup.version)) {
    throw new Error("形式番号2または3のバックアップを選んでください。");
  }
  const sessions = backup.sessions ?? [];
  if (!Array.isArray(sessions) || sessions.some(session =>
    !session || typeof session !== "object" || Array.isArray(session) ||
    !Array.isArray(session.games ?? [])
  )) {
    throw new Error("バックアップファイルの形式が正しくありません。");
  }
  return {
    sessions: sessions.length,
    games: sessions.reduce((sum, session) => sum + (session.games?.length ?? 0), 0),
  };
}

closeDialogButton.addEventListener("click", () => dialog.close());
dialog.addEventListener("cancel", event => {
  if (mutationInProgress) event.preventDefault();
});
sessionSelect.addEventListener("change", () => {
  showMessage(sessionActionMessage, "");
  selectSession();
});

sessionForm.addEventListener("submit", async event => {
  event.preventDefault();
  const wasEditing = editingSessionID !== null;
  await runMutation(sessionMessage, wasEditing ? "更新中…" : "作成中…", async () => {
    const session = await api(wasEditing ? `/api/sessions/${editingSessionID}` : "/api/sessions", {
      method: wasEditing ? "PUT" : "POST",
      headers: wasEditing ? {"X-Record-Version": String(editingSessionVersion)} : {},
      body: JSON.stringify({
        name: sessionNameInput.value,
        playedAt: sessionDateInput.value,
      }),
    });
    sessionForm.reset();
    dialog.close();
    showMessage(sessionActionMessage, wasEditing ? "対局日を更新しました。" : "対局日を作成しました。");
    await loadSessions(session.id);
  });
});

editSessionButton.addEventListener("click", () => {
  const session = currentSessions.find(item => item.id === Number(sessionSelect.value));
  if (!session) return;
  editingSessionID = session.id;
  editingSessionVersion = session.version;
  sessionNameInput.value = session.name;
  sessionDateInput.value = session.playedAt.slice(0, 10);
  document.querySelector("#session-dialog-title").textContent = "対局日を編集";
  saveSessionButton.textContent = "変更を保存";
  showMessage(sessionMessage, "");
  dialog.showModal();
});

deleteSessionButton.addEventListener("click", async () => {
  if (mutationInProgress) return;
  const session = currentSessions.find(item => item.id === Number(sessionSelect.value));
  if (!session || !confirm(`「${session.name}」と、その半荘結果をすべて削除しますか？`)) return;
  await runMutation(sessionActionMessage, "削除中…", async () => {
    await api(`/api/sessions/${session.id}`, {method: "DELETE", headers: {"X-Record-Version": String(session.version)}});
    currentSessions = currentSessions.filter(item => item.id !== session.id);
    updateSessionOptions("");
    showMessage(sessionActionMessage, "対局日を削除しました。");
    await loadSessions();
  });
});

function escapeHTML(value) {
  const element = document.createElement("span");
  element.textContent = value;
  return element.innerHTML;
}

async function refreshView() {
  if (document.hidden || refreshing || gamesRequest || mutationInProgress) return;
  const generation = refreshGeneration;
  const id = sessionSelect.value;
  refreshing = true;
  try {
    const [sessions, players, games] = await Promise.all([
      api("/api/sessions"), api("/api/players"), id ? api(`/api/sessions/${id}/games`) : null,
    ]);
    if (generation !== refreshGeneration || document.hidden || gamesRequest || mutationInProgress) return;
    const catalogChanged = players.length !== playerCatalog.size || players.some(p => playerCatalog.get(p.id) !== p.name);
    if (catalogChanged) applyPlayers(players);
    showMessage(sessionListMessage, "");
    if (JSON.stringify(sessions) !== JSON.stringify(currentSessions)) {
      currentSessions = sessions;
      updateSessionOptions(id, true);
    }
    if (games && (catalogChanged || !retryHistoryButton.hidden || JSON.stringify(games) !== JSON.stringify(currentGames))) {
      applyGames(games);
    }
    retryHistoryButton.hidden = true;
    updateControls();
    showMessage(historyLoadMessage, id && !sessions.some(session => String(session.id) === id)
      ? "この対局日は削除されました。別の対局日を選んでください。" : "");
  } catch (error) {
    if (generation === refreshGeneration && !mutationInProgress) {
      showMessage(id ? historyLoadMessage : sessionListMessage, "更新を待っています。接続が戻ると自動で再取得します。");
    }
  } finally {
    refreshing = false;
  }
}

async function startView() {
  await refreshView();
  setInterval(refreshView, 5000);
  document.addEventListener("visibilitychange", refreshView);
}
startView();
updateTotal();
