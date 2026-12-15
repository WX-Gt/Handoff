import UserGuide from "./UserGuide";
import React from "react";
import {desktop} from "./desktop";
import {NetworkSettings,SettingsButton} from "./NetworkSettings";

export type WorkspaceSection = "board" | "inbox";

export interface WorkspaceFrameProps {
  children: React.ReactNode;
  picker: React.ReactNode;
  tabs: React.ReactNode;
  solo: boolean;
  me: string;
  section: WorkspaceSection;
  unread: number;
  onSection: (s: WorkspaceSection) => void;
  onLogout: () => void;
  onPublish: () => void;
}

const S = "main.workspace.hf-shell";

const CSS = `
${S}{
  --hf-ink:#2a211c;
  --hf-ink-2:#54453c;
  --hf-ink-3:#725f54;
  --hf-line:#e7ddd3;
  --hf-line-2:#d6c6b4;
  --hf-line-soft:#efe6db;
  --hf-rail:#f1ece4;
  --hf-page:#f8f5ef;
  --hf-queue:#f6f1ea;
  --hf-paper:#fffdf9;
  --hf-wash:#fbf8f3;
  --hf-accent:#b64e20;
  --hf-success:#45664d;
  --hf-success-soft:#eaf0e6;
  --hf-success-line:#d5e2d2;
  --hf-amber:#885413;
  --hf-amber-soft:#fff0d7;
  --hf-active:#a54113;
  --hf-active-soft:#ffecdd;
  --hf-accent-ink:#943d18;
  --hf-accent-hover:#963e18;
  --hf-accent-soft:#f9e9dc;
  --hf-ring:rgba(169,72,31,.2);
  --hf-danger:#9a2f22;
  --hf-sans:"Source Han Sans SC","Noto Sans CJK SC","Noto Sans SC","PingFang SC","Hiragino Sans GB","Microsoft YaHei UI","Microsoft YaHei",system-ui,-apple-system,"Segoe UI",sans-serif;
  --hf-serif:"Source Han Serif SC","Noto Serif CJK SC","Noto Serif SC","Songti SC","STSong","SimSun",serif;
  --hf-mono:ui-monospace,"SFMono-Regular","Cascadia Mono",Consolas,"Liberation Mono",monospace;
  --hf-rail-w:76px;
  box-sizing:border-box;
  display:grid;
  grid-template-columns:var(--hf-rail-w) minmax(0,1fr);
  grid-template-rows:minmax(0,1fr);
  width:100%;
  max-width:none;
  height:100vh;
  height:100dvh;
  min-height:0;
  margin:0;
  padding:0;
  gap:0;
  overflow:hidden;
  background:var(--hf-page);
  color:var(--hf-ink);
  font-family:var(--hf-sans);
  font-size:14px;
  line-height:1.55;
  font-weight:400;
  letter-spacing:0;
  text-rendering:optimizeLegibility;
  -webkit-font-smoothing:antialiased;
  scrollbar-color:#d6c4b0 transparent;
}
${S} *,
${S} *::before,
${S} *::after{box-sizing:border-box}
${S} [hidden]{display:none !important}

${S} ::-webkit-scrollbar{width:10px;height:10px}
${S} ::-webkit-scrollbar-thumb{background:#dccbb8;border-radius:10px;border:3px solid transparent;background-clip:padding-box}
${S} ::-webkit-scrollbar-thumb:hover{background:#cdb8a1;background-clip:padding-box;border:3px solid transparent}
${S} ::-webkit-scrollbar-track{background:transparent}

${S} :is(button,a,input,select,textarea,summary,[tabindex]):focus{outline:none}
${S} :is(button,a,input,select,textarea,summary,[tabindex]):focus-visible{
  outline:2px solid var(--hf-accent);
  outline-offset:2px;
  box-shadow:0 0 0 5px var(--hf-ring);
}
${S} .hf-sr{
  position:absolute !important;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap;border:0;
}

/* ---------- Rail ---------- */
${S} > .hf-rail{
  grid-column:1;
  grid-row:1;
  display:flex;
  flex-direction:column;
  align-items:center;
  gap:6px;
  min-height:0;
  padding:16px 8px 14px;
  background:var(--hf-rail);
  border-right:1px solid var(--hf-line);
  overflow-x:hidden;
  overflow-y:auto;
  scrollbar-width:none;
}
${S} > .hf-rail::-webkit-scrollbar{display:none}
${S} .hf-brand{
  display:grid;
  place-items:center;
  flex:none;
  width:40px;
  height:40px;
  margin:0 0 18px;
  border-radius:11px;
  color:var(--hf-ink);
  box-shadow:0 1px 0 rgba(255,255,255,.6),0 1px 2px rgba(42,33,28,.16);
}
${S} .hf-brand img{display:block;width:100%;height:100%}
${S} .hf-wordmark{display:none}
@media(min-width:960px){
  ${S} .hf-mast .hf-eyebrow{padding-right:18px;line-height:26px}
  ${S} .hf-section-name{display:none}
  ${S} .hf-wordmark{display:inline-flex;align-items:center;gap:11px;font:600 23px/1.2 Georgia,serif;letter-spacing:-.7px;text-transform:none;color:var(--hf-ink)}
  ${S} .hf-wordmark::before{content:"";height:19px;width:4px;background:#d86530;transform:skew(-29deg);border-radius:1px}
}
${S} .hf-navlist{
  list-style:none;
  margin:0;
  padding:0;
  display:flex;
  flex-direction:column;
  gap:4px;
  width:100%;
}
${S} .hf-navlist > li{margin:0;padding:0}
${S} .hf-navbtn{
  appearance:none;
  -webkit-appearance:none;
  position:relative;
  display:flex;
  flex-direction:column;
  align-items:center;
  justify-content:center;
  gap:4px;
  width:100%;
  min-height:52px;
  margin:0;
  padding:8px 2px 7px;
  border:0;
  border-radius:10px;
  background:transparent;
  color:var(--hf-ink-2);
  font:inherit;
  font-size:11.5px;
  line-height:1.2;
  font-weight:400;
  letter-spacing:.06em;
  text-align:center;
  cursor:pointer;
  transition:background-color .16s ease,color .16s ease,box-shadow .16s ease;
}
${S} .hf-navbtn svg{display:block;width:20px;height:20px;flex:none}
${S} .hf-navbtn .hf-navlabel{white-space:nowrap}
${S} .hf-navbtn[aria-current="page"]{
  background:var(--hf-paper);
  color:var(--hf-accent-ink);
  font-weight:500;
  box-shadow:inset 0 0 0 1px var(--hf-line),0 1px 2px rgba(42,33,28,.05);
}
${S} .hf-navbtn[aria-current="page"]::before{
  content:"";
  position:absolute;
  left:-8px;
  top:12px;
  bottom:12px;
  width:3px;
  border-radius:0 3px 3px 0;
  background:var(--hf-accent);
}
${S} .hf-badge{
  position:absolute;
  top:5px;
  right:calc(50% - 21px);
  min-width:18px;
  height:18px;
  padding:0 5px;
  border-radius:9px;
  background:var(--hf-accent);
  color:#fff;
  font-size:10.5px;
  font-weight:500;
  line-height:18px;
  letter-spacing:0;
  text-align:center;
  font-variant-numeric:tabular-nums;
  box-shadow:0 0 0 2px var(--hf-rail);
}
${S} .hf-navbtn[aria-current="page"] .hf-badge{box-shadow:0 0 0 2px var(--hf-paper)}
${S} .hf-rail-foot{
  margin-top:auto;
  display:flex;
  flex-direction:column;
  align-items:center;
  gap:6px;
  width:100%;
  padding-top:12px;
  border-top:1px solid var(--hf-line);
}
${S} .hf-member{
  display:flex;
  flex-direction:column;
  align-items:center;
  gap:5px;
  width:100%;
  min-width:0;
  padding:4px 2px 6px;
  color:var(--hf-ink-3);
  font-size:11px;
  line-height:1.2;
}
${S} .hf-avatar{
  display:grid;
  place-items:center;
  flex:none;
  width:32px;
  height:32px;
  border-radius:50%;
  background:#ead9c6;
  border:1px solid var(--hf-line-2);
  color:var(--hf-accent-ink);
  font-family:var(--hf-serif);
  font-size:14px;
  font-weight:600;
  line-height:1;
}
${S}[data-solo="true"] .hf-avatar{background:var(--hf-paper)}
${S} .hf-member-name{
  display:block;
  max-width:100%;
  overflow:hidden;
  text-overflow:ellipsis;
  white-space:nowrap;
}
${S} .hf-signout{min-height:48px;color:var(--hf-ink-3)}

/* ---------- Stage & masthead ---------- */
${S} > .hf-stage{
  grid-column:2;
  grid-row:1;
  display:flex;
  flex-direction:column;
  min-width:0;
  min-height:0;
}
${S} .hf-mast{
  position:relative;
  flex:none;
  display:flex;
  align-items:center;
  gap:16px;
  flex-wrap:nowrap;
  min-width:0;
  padding:9px 28px;
  background:var(--hf-page);
  border-bottom:1px solid var(--hf-line);
}
${S} .hf-mast-text{
  display:flex;
  align-items:baseline;
  gap:12px;
  flex:1 1 auto;
  min-width:0;
}
${S} .hf-eyebrow{
  flex:none;
  padding-right:12px;
  border-right:1px solid var(--hf-line-2);
  color:var(--hf-ink-3);
  font-size:12px;
  line-height:1.2;
  letter-spacing:.14em;
  white-space:nowrap;
}
${S} .hf-title{
  min-width:0;
  margin:0;
  padding:0;
  overflow:hidden;
  color:var(--hf-ink);
  font-family:var(--hf-serif);
  font-size:19px;
  font-weight:600;
  line-height:1.3;
  letter-spacing:.02em;
  text-overflow:ellipsis;
  white-space:nowrap;
}
${S} .hf-tag{
  flex:none;
  align-self:center;
  padding:2px 8px;
  border:1px solid var(--hf-line-2);
  border-radius:999px;
  color:var(--hf-ink-3);
  font-size:11px;
  line-height:1.4;
  letter-spacing:.08em;
}
${S} .guide-open{padding:4px;background:transparent;border:none;color:var(--hf-accent-ink);font-size:13px;cursor:pointer;white-space:nowrap}
${S} .guide-panel{margin:auto;box-sizing:border-box;width:min(760px,95vw);height:min(800px,90dvh);padding:clamp(14px,3vw,28px);border:1px solid #ddcebd;border-radius:14px;background:#fffdf9;color:#372f29;white-space:normal;text-align:left;overflow:hidden}
${S} .guide-panel[open]{display:flex;flex-direction:column;gap:14px}
${S} .guide-panel::backdrop{background:#271e184d}
${S} .guide-panel header{display:flex;align-items:center;gap:12px;font-size:14px}
${S} .guide-panel a{margin-left:auto;color:#824725;font-size:13px}
${S} .guide-panel select{width:100%;min-height:38px;font:inherit}
${S} .guide-panel article{overflow:auto;overscroll-behavior:contain;min-height:0;line-height:1.85;font-size:15px;overflow-wrap:anywhere;padding-right:8px}
${S} .guide-panel h2{font-family:"Source Han Serif SC",SimSun,serif;font-size:21px;margin:6px 0 14px}
${S} .guide-panel :is(pre,.md-table){overflow:auto;max-width:100%}
${S} .guide-panel :is(td,th){padding:6px 10px;border-bottom:1px solid #e7ded2;text-align:left}
@media(max-width:520px){${S} .hf-eyebrow{display:none}}
${S} .hf-mast-actions{
  display:flex;
  align-items:center;
  gap:10px;
  flex:none;
}
${S} .hf-publish{
  appearance:none;
  -webkit-appearance:none;
  display:inline-flex;
  align-items:center;
  justify-content:center;
  height:34px;
  margin:0;
  padding:0 15px;
  border:1px solid var(--hf-accent-ink);
  border-radius:8px;
  background:var(--hf-accent);
  color:#fff;
  font:inherit;
  font-size:13.5px;
  font-weight:500;
  line-height:1;
  letter-spacing:.04em;
  white-space:nowrap;
  cursor:pointer;
  box-shadow:inset 0 1px 0 rgba(255,255,255,.14),0 1px 2px rgba(110,45,15,.22);
  transition:background-color .16s ease,box-shadow .16s ease;
}
${S} .hf-publish:active{background:var(--hf-accent-ink)}

/* ---------- Body ---------- */
${S} .ws-body{
  position:relative;
  flex:1 1 auto;
  min-width:0;
  min-height:0;
  margin:0;
  max-width:none;
  padding:18px clamp(16px,2vw,28px) 20px;
  overflow:auto;
  background:transparent;
}

/* ---------- Board: shared ---------- */
${S} .board{min-width:0;margin:0;max-width:none;background:transparent;border:0;box-shadow:none}
${S} .board .ws-board-head > h2{
  margin:0;
  color:var(--hf-ink);
  font-family:var(--hf-sans);
  font-size:14px;
  font-weight:600;
  line-height:1.3;
  letter-spacing:.06em;
  white-space:nowrap;
}
${S} .board .ws-board-head > small.board-totals{
  display:flex;align-items:center;gap:12px;
  margin:0;
  color:var(--hf-ink-3);
  font-size:12px;
  font-weight:400;
  line-height:1.3;
  font-variant-numeric:tabular-nums;
  white-space:nowrap;
  overflow:hidden;
  text-overflow:ellipsis;
  min-width:0;
}
${S} .board .ws-board-head > input[type="search"]{
  appearance:none;
  -webkit-appearance:none;
  width:100%;
  min-width:0;
  height:32px;
  margin:0;
  padding:0 10px 0 31px;
  border:1px solid var(--hf-line-2);
  border-radius:8px;
  background:var(--hf-paper) url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 20 20' fill='none' stroke='%23725f54' stroke-width='1.6' stroke-linecap='round'%3E%3Ccircle cx='8.5' cy='8.5' r='5'/%3E%3Cpath d='m12.5 12.5 4 4'/%3E%3C/svg%3E") no-repeat 10px 50% / 15px 15px;
  color:var(--hf-ink);
  font:inherit;
  font-size:13px;
  line-height:1;
  box-shadow:none;
  transition:border-color .16s ease,box-shadow .16s ease;
}
${S} .board .ws-board-head > input[type="search"]::placeholder{color:var(--hf-ink-3);opacity:1}
${S} .board .ws-board-head > input[type="search"]:focus{border-color:var(--hf-accent)}
${S} .board .ws-board-head > input[type="search"]::-webkit-search-cancel-button{cursor:pointer}

${S} .board nav.ws-filters{
  display:flex;
  align-items:center;
  gap:5px;
  min-width:0;
  margin:0;
  overflow-x:auto;
  overflow-y:hidden;
  scrollbar-width:none;
  background:transparent;
  border:0;
}
${S} .board nav.ws-filters select{
  flex:none;width:auto;height:34px;margin:0 10px 0 0;padding:0 9px;
  font:400 13px var(--hf-sans);color:var(--hf-ink-2);
  background-color:var(--hf-paper);border:1px solid var(--hf-line-2);border-radius:7px;
}
${S} .board nav.ws-filters::-webkit-scrollbar{display:none}
${S} .board nav.ws-filters :is(button,a){
  appearance:none;
  -webkit-appearance:none;
  display:inline-flex;
  align-items:center;
  gap:6px;
  flex:none;
  height:34px;
  margin:0;
  padding:0 12px;
  border:1px solid transparent;
  border-radius:999px;
  background:transparent;
  color:var(--hf-ink-2);
  font:inherit;
  font-size:12.5px;
  font-weight:400;
  line-height:1;
  white-space:nowrap;
  text-decoration:none;
  cursor:pointer;
  transition:background-color .16s ease,color .16s ease,border-color .16s ease;
}
${S} .board nav.ws-filters :is(button,a):is([aria-pressed="true"],[aria-selected="true"],[aria-current]:not([aria-current="false"]),.active,.selected,.is-active,.on){
  background:var(--hf-accent-soft);
  border-color:rgba(169,72,31,.22);
  color:var(--hf-accent-ink);
  font-weight:500;
}
${S} .board nav.ws-filters :is(button,a) :is(span,small,em){font-style:normal;font-size:11px;color:inherit;opacity:.8;font-variant-numeric:tabular-nums}

/* ---------- Queue ---------- */
${S} .board aside.ws-list{
  margin:0;
  background:var(--hf-queue);
  color:var(--hf-ink);
  scrollbar-width:thin;
}
${S} .board aside.ws-list > :not(button){
  margin:0;
  padding:6px 10px 8px;
  color:var(--hf-ink-3);
  font-size:11.5px;
  font-weight:500;
  line-height:1.4;
  letter-spacing:.1em;
}
${S} .board aside.ws-list > button{
  appearance:none;
  -webkit-appearance:none;
  position:relative;
  display:grid;
  grid-template-columns:minmax(0,1fr) auto;
  grid-template-areas:"title status" "meta meta";
  align-items:start;
  column-gap:10px;
  row-gap:7px;
  flex:none;
  width:100%;
  min-width:0;
  height:auto;
  margin:0;
  padding:14px;
  border:0;
  border-radius:8px;
  background:transparent;
  color:var(--hf-ink);
  font:inherit;
  font-weight:400;
  text-align:left;
  box-shadow:none;
  cursor:pointer;
  transition:background-color .14s ease,box-shadow .14s ease;
}
${S} .board aside.ws-list > button + button{margin-top:4px}
${S} .board aside.ws-list > button .ws-status{grid-area:status}
${S} .board aside.ws-list > button strong{
  grid-area:title;
  display:-webkit-box;
  -webkit-box-orient:vertical;
  -webkit-line-clamp:2;
  overflow:hidden;
  min-width:0;
  color:var(--hf-ink);
  font:500 14px/1.55 var(--hf-sans);
  overflow-wrap:anywhere;
}
${S} .board aside.ws-list > button small{
  grid-area:meta;
  display:block;
  min-width:0;
  overflow:hidden;
  color:var(--hf-ink-3);
  font-size:12px;
  font-weight:400;
  line-height:1.4;
  text-overflow:ellipsis;
  white-space:nowrap;
}
${S} .board aside.ws-list > button:is([aria-current]:not([aria-current="false"]),[aria-pressed="true"],[aria-selected="true"],.active,.selected,.is-active,.on){
  background:var(--hf-paper);
  box-shadow:0 0 0 1px var(--hf-line),0 1px 3px rgba(42,33,28,.06);
}
${S} .board aside.ws-list > button:is([aria-current]:not([aria-current="false"]),[aria-pressed="true"],[aria-selected="true"],.active,.selected,.is-active,.on)::before{
  content:"";
  position:absolute;
  left:0;
  top:11px;
  bottom:11px;
  width:2.5px;
  border-radius:0 2px 2px 0;
  background:var(--hf-accent);
}
${S} .board .ws-status{
  display:inline-flex;
  align-items:center;
  gap:5px;
  max-width:100%;
  padding:3px 8px 3px 7px;
  border-radius:999px;
  background:#ece1d3;
  color:var(--hf-ink-2);
  font-size:11px;
  font-weight:500;
  line-height:1.3;
  letter-spacing:.04em;
  white-space:nowrap;
}
${S} .board .ws-status::before{
  content:"";
  flex:none;
  width:5px;
  height:5px;
  border-radius:50%;
  background:currentColor;
}

/* ---------- Reading area ---------- */
${S} .board .reading-area{
  position:relative;
  min-width:0;
  margin:0;
  background-color:var(--hf-paper);
  color:var(--hf-ink);
}
${S} .board .reading-area > article.ws-detail{
  min-width:0;
  margin:0 auto;
  padding:28px clamp(22px,3.4vw,52px) 48px;
  container-type:inline-size;
  max-width:920px;
  background:transparent;
  border:0;
  box-shadow:none;
}
${S} .board .ws-detail :is(h1,h2,h3){
  font-family:var(--hf-serif);
  color:var(--hf-ink);
  overflow-wrap:anywhere;
}
${S} .board .ws-detail > :is(h1,h2,h3),
${S} .board .ws-detail .task-meta :is(h1,h2,h3){
  margin:0 0 8px;
  font-size:24px;
  font-weight:600;
  line-height:1.35;
  letter-spacing:.02em;
}
${S} .board .ws-detail .task-meta{
  display:flex;
  flex-wrap:wrap;
  align-items:baseline;
  gap:9px 24px;
  min-width:0;
  margin:10px 0;
  padding:0;
  border:0;
  color:var(--hf-ink-3);
  font-size:12.5px;
  line-height:1.6;
  font-weight:400;
}
${S} .board .ws-detail .task-meta > :is(h1,h2,h3,p){flex-basis:100%}
${S} .board .ws-detail .task-meta :is(strong,b){color:var(--hf-ink-2);font-weight:500}
${S} .board .ws-detail .task-meta > *{min-width:0;overflow-wrap:anywhere}
${S} .board .ws-detail .task-meta dt{flex:none;color:var(--hf-ink-3)}
${S} .board .ws-detail .task-meta dd{color:var(--hf-ink);font-size:13px}
@container (max-width:485px){
  ${S} .board .ws-detail .task-meta{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px 12px}
}

${S} .board .ws-detail .decision-row{
  display:flex;
  flex-wrap:wrap;
  align-items:center;
  gap:8px;
  min-width:0;
  margin:0 0 14px;
  padding:9px 10px;
  border:1px solid var(--hf-line);
  border-radius:10px;
  background:var(--hf-wash);
}
${S} .board .ws-detail .decision-row > :is(span,p,small,label){color:var(--hf-ink-2);font-size:12.5px;margin:0}
${S} .board .ws-detail .decision-row :is(button,a){
  appearance:none;
  -webkit-appearance:none;
  display:inline-flex;
  align-items:center;
  justify-content:center;
  gap:6px;
  height:32px;
  margin:0;
  padding:0 13px;
  border:1px solid var(--hf-line-2);
  border-radius:7px;
  background:var(--hf-paper);
  color:var(--hf-ink);
  font:inherit;
  font-size:13px;
  font-weight:500;
  line-height:1;
  white-space:nowrap;
  text-decoration:none;
  cursor:pointer;
  transition:background-color .14s ease,border-color .14s ease;
}
${S} .board .ws-detail .decision-row :is(button,a):is(.primary,[data-variant="primary"],[type="submit"]){
  background:var(--hf-accent);
  border-color:var(--hf-accent-ink);
  color:#fff;
}
${S} .board .ws-detail .decision-row :is(button,a):is(.danger,[data-variant="danger"]){color:var(--hf-danger);border-color:#e2c3bb}
${S} .board .ws-detail .decision-row :is(button):disabled{opacity:.5;cursor:not-allowed}
${S} .board .ws-detail .decision-row :is(input:not([type="checkbox"]):not([type="radio"]),select,textarea){
  min-width:0;
  flex:1 1 180px;
  height:32px;
  margin:0;
  padding:0 10px;
  border:1px solid var(--hf-line-2);
  border-radius:7px;
  background:var(--hf-paper);
  color:var(--hf-ink);
  font:inherit;
  font-size:13px;
}
${S} .board .ws-detail .decision-row textarea{height:auto;min-height:64px;padding:8px 10px;line-height:1.6;resize:vertical}

${S} .board .ws-detail .manual-handoff{
  margin:12px 0 18px;padding:14px;
  border:1px solid var(--hf-line-2);border-radius:10px;background:var(--hf-wash)
}
${S} .board .ws-detail .manual-handoff .decision-row{margin:0;padding:0;border:0}
${S} .board .ws-detail .manual-handoff .decision-row :is(button,a){height:38px;font-size:14px}
${S} .board .ws-detail .manual-handoff .decision-row button{color:var(--hf-accent-ink);border-color:var(--hf-accent)}
${S} .board .ws-detail .manual-handoff input[hidden]{display:none}
${S} .board .ws-detail .manual-handoff > p{font-size:13px;margin:10px 0;color:var(--hf-ink-2)}
${S} .board .ws-detail .manual-handoff details{margin:0;padding:0;background:var(--hf-paper)}
${S} .board .ws-detail .manual-handoff details textarea{width:100%;padding:10px 14px;font-family:var(--hf-mono)}
@media(max-width:500px){
  ${S} .board .ws-detail .manual-handoff .decision-row :is(button,a){flex:1 1 115px;padding-inline:6px}
}

${S} .board .ws-detail .evidence-toggle{
  appearance:none;
  -webkit-appearance:none;
  align-items:center;
  gap:6px;
  height:30px;
  margin:0 0 12px;
  padding:0 12px;
  border:1px solid var(--hf-line);
  border-radius:999px;
  background:transparent;
  color:var(--hf-ink-2);
  font:inherit;
  font-size:12.5px;
  font-weight:400;
  line-height:1;
  cursor:pointer;
  transition:background-color .14s ease,color .14s ease,border-color .14s ease;
}
${S} .board .ws-detail .evidence-toggle[aria-expanded="true"],
${S} .board .ws-detail .evidence-toggle[aria-pressed="true"]{
  background:var(--hf-accent-soft);
  border-color:rgba(169,72,31,.22);
  color:var(--hf-accent-ink);
}

${S} .board .ws-detail details{
  min-width:0;
  margin:0 0 18px;
  border:1px solid var(--hf-line);
  border-radius:10px;
  background:var(--hf-wash);
  color:var(--hf-ink-2);
  font-size:13px;
  line-height:1.7;
  overflow-wrap:anywhere;
}
${S} .board .ws-detail details > summary{
  position:relative;
  list-style:none;
  margin:0;
  padding:10px 14px 10px 32px;
  color:var(--hf-ink);
  font-size:13px;
  font-weight:500;
  line-height:1.4;
  letter-spacing:.04em;
  cursor:pointer;
  border-radius:10px;
  user-select:none;
}
${S} .board .ws-detail .decision-row > details{margin:0;padding:0}
${S} .board .ws-detail .decision-row > details[open]{flex-basis:100%}
${S} .board .ws-detail .decision-row > details:not([open]) > summary{padding-block:5px;min-height:30px}
${S} .board .ws-detail details > summary::-webkit-details-marker{display:none}
${S} .board .ws-detail details > summary::marker{content:""}
${S} .board .ws-detail details > summary::before{
  content:"";
  position:absolute;
  left:14px;
  top:50%;
  width:6px;
  height:6px;
  margin-top:-4px;
  border-right:1.5px solid var(--hf-ink-3);
  border-bottom:1.5px solid var(--hf-ink-3);
  transform:rotate(-45deg);
  transition:transform .16s ease;
}
${S} .board .ws-detail details[open] > summary{border-bottom:1px solid var(--hf-line);border-radius:10px 10px 0 0}
${S} .board .ws-detail details[open] > summary::before{transform:rotate(45deg);margin-top:-5px}
${S} .board .ws-detail details > :not(summary){margin:0;padding:10px 14px}
${S} .board .ws-detail details > :not(summary) + :not(summary){padding-top:0}
${S} .board .ws-detail details :is(ul,ol){margin:0;padding-left:1.2em}
${S} .board .ws-detail details li + li{margin-top:4px}
${S} .board .ws-detail details a{color:var(--hf-accent-ink)}
${S} .board .ws-detail details :is(pre,code){font-family:var(--hf-mono);font-size:12px}
${S} .board .ws-detail details pre{max-width:100%;overflow:auto;white-space:pre;padding:8px 10px;border-radius:6px;background:var(--hf-queue)}

${S} .ws-detail .diff-controls{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px}
${S} .ws-detail .diff-controls label{display:flex;align-items:center;gap:6px;margin:0}
${S} .ws-detail .diff-controls select{width:auto;margin:0}
${S} .ws-detail .diff-controls button[aria-pressed=true]{background:var(--hf-accent);color:white}
${S} .ws-detail .version-diff .diff-controls{margin-block:8px}
${S} .ws-detail .version-diff :is(pre,.diff-lines){
  max-height:52vh;overflow:auto;border:1px solid var(--hf-line);border-radius:6px;
  background:#fffefa;font:13px/1.75 var(--hf-mono);white-space:pre-wrap;overflow-wrap:anywhere;
}
${S} .ws-detail .diff-lines > div{display:grid;grid-template-columns:4ch 4ch 2ch minmax(0,1fr);gap:4px;padding:2px 6px}
${S} .ws-detail .diff-lines span{text-align:right;color:var(--hf-ink-3);font-size:12px;user-select:none}
${S} .ws-detail .diff-lines span:last-of-type{color:inherit;text-align:center}
${S} .ws-detail .diff-lines code{white-space:pre-wrap;overflow-wrap:anywhere;background:transparent;color:inherit;padding:0}
${S} .ws-detail .diff-lines .add{background:#e5f1e6;color:#25543c}
${S} .ws-detail .diff-lines .remove{background:#fae9df;color:#883a25}

${S} .board .ws-detail .delivery-timeline ol{
  list-style:none;margin:0;padding:14px 16px;max-height:26rem;overflow:auto;
}
${S} .board .ws-detail .delivery-timeline ol li{
  position:relative;margin:0;padding:0 0 14px 16px;line-height:1.65;
  border-left:1px solid var(--hf-line-2);overflow-wrap:anywhere;
}
${S} .board .ws-detail .delivery-timeline li:last-child{border-color:transparent;padding-bottom:0}
${S} .board .ws-detail .delivery-timeline li::before{
  content:"";position:absolute;left:-4px;top:7px;width:7px;height:7px;
  background:var(--hf-line-2);border-radius:50%;
}
${S} .board .ws-detail .delivery-timeline li:first-child::before{background:var(--hf-accent)}
${S} .board .ws-detail .delivery-timeline li[data-success=true]::before{background:var(--hf-success)}
${S} .board .ws-detail .delivery-timeline li[data-success=true] div:first-child span{color:var(--hf-success)}
${S} .board .ws-detail .delivery-timeline li div:first-child{display:flex;align-items:baseline;flex-wrap:wrap;gap:0 9px;color:var(--hf-ink)}
${S} .board .ws-detail .delivery-timeline li span:nth-child(2){color:var(--hf-accent-ink)}
${S} .board .ws-detail .delivery-timeline :is(time,li div:last-child){color:var(--hf-ink-2);font-size:12px}
${S} .board .ws-detail .delivery-timeline time{margin-left:auto;font-variant-numeric:tabular-nums}
@media(max-width:540px){
  ${S} .board .ws-detail .delivery-timeline time{width:100%}
}

/* ---------- Manuscript ---------- */
${S} .board .ws-detail .md-reading{
  position:relative;
  min-width:0;
  max-width:42em;
  margin:0;
  padding:20px 0 0;
  border-top:1px solid var(--hf-line);
  color:#33281f;
  font-size:15px;
  font-weight:400;
  line-height:1.9;
  letter-spacing:.01em;
  overflow-wrap:break-word;
  word-break:normal;
}
${S} .board .ws-detail .md-reading::before{
  content:"";
  position:absolute;
  left:0;
  top:-1px;
  width:28px;
  height:2px;
  background:var(--hf-accent);
}
${S} .board .ws-detail .md-reading > :first-child{margin-top:0}
${S} .board .ws-detail .md-reading :is(h1,h2,h3,h4,h5,h6){
  font-family:var(--hf-serif);
  color:var(--hf-ink);
  font-weight:600;
  line-height:1.45;
  letter-spacing:.02em;
  margin:1.6em 0 .55em;
}
${S} .board .ws-detail .md-reading h1{font-size:23px}
${S} .board .ws-detail .md-reading h2{font-size:19.5px;padding-bottom:.3em;border-bottom:1px solid var(--hf-line-soft)}
${S} .board .ws-detail .md-reading h3{font-size:17px}
${S} .board .ws-detail .md-reading :is(h4,h5,h6){font-size:15px}
${S} .board .ws-detail .md-reading p{margin:0 0 1em}
${S} .board .ws-detail .md-reading :is(strong,b){font-weight:600;color:var(--hf-ink)}
${S} .board .ws-detail .md-reading a{color:var(--hf-accent-ink);text-decoration:underline;text-decoration-thickness:1px;text-underline-offset:3px;text-decoration-color:rgba(169,72,31,.4)}
${S} .board .ws-detail .md-reading :is(ul,ol){margin:0 0 1em;padding-left:1.5em}
${S} .board .ws-detail .md-reading li{margin:.2em 0}
${S} .board .ws-detail .md-reading li::marker{color:var(--hf-ink-3)}
${S} .board .ws-detail .md-reading blockquote{
  margin:0 0 1em;
  padding:.2em 0 .2em 1em;
  border-left:2px solid #e3c2ad;
  color:var(--hf-ink-2);
}
${S} .board .ws-detail .md-reading code{
  padding:.12em .38em;
  border-radius:4px;
  background:var(--hf-queue);
  color:var(--hf-ink);
  font-family:var(--hf-mono);
  font-size:.86em;
}
${S} .board .ws-detail .md-reading pre{
  max-width:100%;
  margin:0 0 1.1em;
  padding:12px 14px;
  overflow:auto;
  border:1px solid var(--hf-line);
  border-radius:8px;
  background:var(--hf-wash);
  font-size:13px;
  line-height:1.6;
}
${S} .board .ws-detail .md-reading pre code{padding:0;background:transparent;font-size:inherit;white-space:pre}
${S} .board .ws-detail .md-reading table{
  display:block;
  width:max-content;
  max-width:100%;
  margin:0 0 1.1em;
  overflow:auto;
  border-collapse:collapse;
  font-size:13.5px;
  line-height:1.6;
}
${S} .board .ws-detail .md-reading :is(th,td){padding:6px 12px;border:1px solid var(--hf-line);text-align:left;vertical-align:top}
${S} .board .ws-detail .md-reading th{background:var(--hf-queue);font-weight:500;color:var(--hf-ink)}
${S} .board .ws-detail .md-reading img{max-width:100%;height:auto;border-radius:6px}
${S} .board .ws-detail .md-reading hr{height:0;margin:1.6em 0;border:0;border-top:1px solid var(--hf-line)}

${S} .board .back-to-list{
  appearance:none;
  -webkit-appearance:none;
  align-items:center;
  gap:6px;
  margin:0 0 10px;
  padding:7px 12px 7px 10px;
  border:1px solid var(--hf-line);
  border-radius:999px;
  background:var(--hf-paper);
  color:var(--hf-ink-2);
  font:inherit;
  font-size:13px;
  font-weight:400;
  line-height:1.2;
  cursor:pointer;
}

@media (hover:hover){
  ${S} .hf-navbtn:hover{background:rgba(42,33,28,.05);color:var(--hf-ink)}
  ${S} .hf-navbtn[aria-current="page"]:hover{background:var(--hf-paper);color:var(--hf-accent-ink)}
  ${S} .hf-publish:hover{background:var(--hf-accent-hover)}
  ${S} .board nav.ws-filters :is(button,a):hover{background:rgba(42,33,28,.05);color:var(--hf-ink)}
  ${S} .board aside.ws-list > button:hover{background:rgba(255,253,249,.72)}
  ${S} .board .ws-detail .decision-row :is(button,a):not(:disabled):hover{background:var(--hf-wash);border-color:#c9b6a1}
  ${S} .board .ws-detail .decision-row :is(button,a):is(.primary,[data-variant="primary"],[type="submit"]):not(:disabled):hover{background:var(--hf-accent-hover);border-color:var(--hf-accent-ink)}
  ${S} .board .ws-detail .evidence-toggle:hover{border-color:var(--hf-line-2);color:var(--hf-ink)}
  ${S} .board .ws-detail details > summary:hover{color:var(--hf-accent-ink)}
  ${S} .board .back-to-list:hover{color:var(--hf-ink);border-color:var(--hf-line-2)}
}

/* ---------- Desktop board: toolbar + split ---------- */
@media (min-width:761px){
  ${S} .ws-body > .board{height:100%}
  ${S} .board{
    display:grid;
    grid-template-columns:auto minmax(0,1fr) minmax(170px,250px);
    grid-template-rows:auto auto minmax(0,1fr);
    column-gap:14px;
    row-gap:0;
    min-height:0;
    padding:0;
  }
  ${S} .board::before{
    content:"";
    grid-column:1 / -1;
    grid-row:1 / 3;
    border:1px solid var(--hf-line);
    border-radius:12px;
    background:var(--hf-paper);
    box-shadow:0 1px 2px rgba(42,33,28,.04);
  }
  ${S} .board > *{grid-column:1 / -1;min-width:0}
  ${S} .board > .ws-board-head{display:contents}
  ${S} .board > .ws-board-head > h2{font:550 18px/1.4 var(--hf-serif);grid-column:1;grid-row:1;align-self:center;padding:0 0 0 16px;position:relative}
  ${S} .board > .ws-board-head > small.board-totals{grid-column:2;grid-row:1;align-self:center;position:relative}
  ${S} .board > .ws-board-head > input[type="search"]{grid-column:3;grid-row:1;align-self:center;width:calc(100% - 14px);height:36px;margin:11px 14px 11px 0;position:relative}
  ${S} .board > nav.ws-filters{
    grid-column:1 / -1;
    grid-row:2;
    position:relative;
    margin:0 1px 1px;
    padding:9px 16px;
    border-top:1px solid var(--hf-line-soft);
  }
  ${S} .board > .ws-split{grid-row:3;margin-top:16px}
  ${S} .board .ws-split{
    display:grid;
    grid-template-columns:clamp(218px,25%,296px) minmax(0,1fr);
    align-items:stretch;
    grid-template-rows:minmax(0,1fr);
    gap:0;
    min-height:0;
    padding:0;
    border:1px solid var(--hf-line);
    border-radius:12px;
    overflow:hidden;
    background:var(--hf-paper);
    box-shadow:0 1px 2px rgba(42,33,28,.04),0 8px 24px -18px rgba(42,33,28,.18);
  }
  ${S} .board .ws-split > aside.ws-list{
    display:flex;
    flex-direction:column;
    min-height:0;
    max-height:none;
    height:auto;
    padding:8px 8px 18px;
    overflow-x:hidden;
    overflow-y:auto;
    border:0;
    border-right:1px solid var(--hf-line);
    border-radius:0;
  }
  ${S} .board .ws-split > aside.ws-list > :not(button){
    position:sticky;
    top:-8px;
    z-index:1;
    margin:-8px -8px 2px;
    padding:16px 20px 12px;
    background:var(--hf-queue);
  }
  ${S} .board .ws-split > .reading-area{
    min-height:0;
    overflow:auto;
    border:0;
    border-radius:0;
    background-image:none;
    scroll-padding-top:20px;
  }
  ${S} .board .back-to-list{display:none}
}
@media (min-width:761px) and (max-width:1099px){
  ${S} .board aside.ws-list > button{grid-template-areas:"title title" "meta status";align-items:center;column-gap:6px}
  ${S} .board aside.ws-list > button small{font-size:11.5px}
  ${S} .board .reading-area > article.ws-detail{padding:24px}
}
@media (min-width:1100px){
  ${S} .board{
    grid-template-columns:auto auto minmax(0,1fr) minmax(180px,22%);
    grid-template-rows:auto minmax(0,1fr);
  }
  ${S} .board::before{grid-row:1}
  ${S} .board > nav.ws-filters{
    grid-column:3;
    grid-row:1;
    align-self:center;
    margin:10px 0;
    padding:0 0 0 18px;
    border-top:0;
    border-left:1px solid var(--hf-line);
  }
  ${S} .board > .ws-board-head > input[type="search"]{grid-column:4}
  ${S} .board > .ws-split{grid-row:2}
}
@media (min-width:1400px){
  ${S} .board .ws-split{grid-template-columns:minmax(260px,320px) minmax(0,1fr)}
  ${S} .ws-body{padding:18px 28px 22px}
}

@media(min-width:1200px){${S} .has-evidence .reading-area:has(.pinned-evidence:not([hidden])){display:grid;grid-template-columns:minmax(0,1fr) minmax(230px,32%);align-items:start}}
/* ---------- Mobile ---------- */
@media (max-width:760px){
  ${S}{
    display:block;
    height:auto;
    min-height:100vh;
    min-height:100dvh;
    overflow:visible;
  }
  ${S} > .hf-rail{
    position:sticky;
    top:0;
    z-index:30;
    flex-direction:row;
    align-items:center;
    gap:4px;
    height:52px;
    padding:0 10px;
    border-right:0;
    border-bottom:1px solid var(--hf-line);
    overflow-x:auto;
    overflow-y:hidden;
    background:var(--hf-rail);
  }
  ${S} .hf-brand{width:32px;height:32px;margin:0 6px 0 0;border-radius:9px}
  ${S} .hf-navlist{flex-direction:row;width:auto;gap:2px}
  ${S} .hf-navbtn{
    flex-direction:row;
    gap:6px;
    width:auto;
    min-height:38px;
    padding:0 10px;
    font-size:13px;
    letter-spacing:.04em;
    border-radius:9px;
  }
  ${S} .hf-navbtn svg{width:18px;height:18px}
  ${S} .hf-navbtn[aria-current="page"]::before{left:12px;right:12px;top:auto;bottom:-7px;width:auto;height:2px;border-radius:2px 2px 0 0}
  ${S} .hf-badge{position:static;margin-left:-1px;box-shadow:none}
  ${S} .hf-rail-foot{
    flex-direction:row;
    width:auto;
    margin:0 0 0 auto;
    padding:0;
    gap:2px;
    border-top:0;
  }
  ${S} .hf-member{width:auto;padding:0 4px}
  ${S} .hf-member-name{display:none}
  ${S} .hf-avatar{width:28px;height:28px;font-size:13px}
  ${S} .hf-signout{min-height:38px}
  ${S} > .hf-stage{display:block}
  ${S} .hf-mast{padding:10px 14px 9px;gap:10px}
  ${S} .hf-mast-text{gap:9px}
  ${S} .hf-eyebrow{padding-right:9px;font-size:11.5px;letter-spacing:.1em}
  ${S} .hf-title{font-size:16.5px}
  ${S} .hf-tag{display:none}
  ${S} .hf-publish{height:32px;padding:0 12px;font-size:13px}
  ${S} .ws-body{overflow:visible;padding:12px 12px 28px}
  ${S} .board{display:block}
  ${S} .board > .ws-board-head{
    display:flex;
    flex-wrap:wrap;
    align-items:baseline;
    gap:12px;
    margin:0;
    padding:14px;
    border:1px solid var(--hf-line);
    border-bottom:0;
    border-radius:12px 12px 0 0;
    background:var(--hf-paper);
  }
  ${S} .board > .ws-board-head > input[type="search"]{flex:1 1 100%;height:36px;font-size:14px}
  ${S} .board > nav.ws-filters{
    margin:0 0 12px;
    display:grid;grid-template-columns:auto repeat(4,minmax(max-content,1fr));gap:3px;align-items:center;padding:10px;
    border:1px solid var(--hf-line);
    border-top:1px solid var(--hf-line-soft);
    border-radius:0 0 12px 12px;
    background:var(--hf-paper);
  }
  ${S} .board > nav.ws-filters select{margin:0 5px 0 0;padding:0 5px}
  ${S} .board > nav.ws-filters :is(button,a){justify-content:center;height:36px;padding:0 5px}
  ${S} .board .ws-split{display:block;border:0;background:transparent;box-shadow:none}
  ${S} .board aside.ws-list{
    padding:6px 6px 10px;
    border:1px solid var(--hf-line);
    border-radius:12px;
  }
  ${S} .board aside.ws-list > button{padding:12px 12px 12px 14px}
  ${S} .board.mobile-detail aside.ws-list{display:none}
  ${S} .board.mobile-detail > .ws-board-head,
  ${S} .board.mobile-detail > nav.ws-filters{display:none}
  ${S} .board .reading-area{
    border:1px solid var(--hf-line);
    border-radius:12px;
    background-image:none;
  }
  ${S} .board .reading-area > article.ws-detail{padding:18px 16px 30px}
  ${S} .board .ws-detail > :is(h1,h2,h3),
  ${S} .board .ws-detail .task-meta :is(h1,h2,h3){font-size:20px}
  ${S} .board .ws-detail .task-meta{margin:8px 0;padding:0}
  ${S} .board .ws-detail .decision-row{margin-bottom:12px;padding:8px}
  ${S} .board .ws-detail .decision-row :is(button,a){height:36px}
  ${S} .board .ws-detail details{margin-bottom:14px}
  ${S} .board .ws-detail .md-reading{font-size:15px;line-height:1.85;padding-top:16px}
}

@media (max-width:440px){
  ${S} .board > nav.ws-filters{grid-template-columns:repeat(4,minmax(0,1fr));padding:9px 10px;gap:6px 2px}
  ${S} .board > nav.ws-filters select{grid-column:1/-1;width:100%;margin:0;padding:0 9px}
  ${S} .board > nav.ws-filters button{padding:0}
}
@media (max-width:365px){
  ${S} > .hf-rail{padding-inline:6px;gap:0}
  ${S} .hf-navbtn{padding-inline:6px;gap:3px;letter-spacing:0}
  ${S} .hf-brand{margin-right:3px}
  ${S} .hf-mast-actions{gap:4px}
  ${S} .hf-publish{padding-inline:8px}
  ${S} .hf-mast{padding-inline:10px;gap:4px}
}
@media (prefers-reduced-motion:reduce){
  ${S} *,${S} *::before,${S} *::after{transition:none !important;animation:none !important;scroll-behavior:auto !important}
}
@media (forced-colors:active){
  ${S} .hf-navbtn[aria-current="page"]{outline:2px solid CanvasText}
  ${S} .board aside.ws-list > button:is([aria-current]:not([aria-current="false"]),[aria-pressed="true"],[aria-selected="true"],.active,.selected,.is-active,.on){outline:2px solid Highlight}
}
`;

function Icon({ children }: { children: React.ReactNode }) {
  return (
    <svg
      viewBox="0 0 20 20"
      width="20"
      height="20"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {children}
    </svg>
  );
}

function WorkbenchIcon() {
  return (
    <Icon>
      <rect x="3" y="4" width="14" height="12" rx="2" />
      <path d="M3 8h14" />
      <path d="M8 8v8" />
    </Icon>
  );
}

function InboxIcon() {
  return (
    <Icon>
      <path d="M3 11.5 5.2 4.8a1 1 0 0 1 .95-.7h7.7a1 1 0 0 1 .95.7L17 11.5V15a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z" />
      <path d="M3 11.5h4l1 2h4l1-2h4" />
    </Icon>
  );
}

function SignoutIcon() {
  return (
    <Icon>
      <path d="M8.5 4H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3.5" />
      <path d="M12.5 6.5 16 10l-3.5 3.5" />
      <path d="M16 10H8" />
    </Icon>
  );
}

export default function WorkspaceFrame(props: WorkspaceFrameProps) {
  const { children, solo, me, section, unread, onSection, onLogout, onPublish } = props;

  const name = (me || "").trim();
  const initial = (Array.from(name)[0] || "·").toUpperCase();
  const count = Math.max(0, Math.floor(Number.isFinite(unread) ? unread : 0));
  const countText = count > 99 ? "99+" : String(count);
  const sectionLabel = section === "board" ? "项目" : "收件箱";

  return (
    <main
      className="workspace hf-shell"
      data-section={section}
      data-solo={solo ? "true" : "false"}
    >
      <style>{CSS}</style>

      <NetworkSettings key={name} me={name}>
      <nav className="hf-rail" aria-label="主导航">
        <div className="hf-brand" role="img" aria-label="Handoff">
          <img src="/handoff.svg" width="40" height="40" alt=""/>
        </div>

        <ul className="hf-navlist">
          <li>
            <button
              type="button"
              className="hf-navbtn"
              aria-current={section === "board" ? "page" : undefined}
              onClick={() => onSection("board")}
            >
              <WorkbenchIcon />
              <span className="hf-navlabel">项目</span>
            </button>
          </li>
          <li>
            <button
              type="button"
              className="hf-navbtn"
              aria-current={section === "inbox" ? "page" : undefined}
              onClick={() => onSection("inbox")}
            >
              <InboxIcon />
              <span className="hf-navlabel">收件箱</span>
              {count > 0 ? (
                <span className="hf-badge" aria-hidden="true">
                  {countText}
                </span>
              ) : null}
              {count > 0 ? <span className="hf-sr">（{count} 条未读）</span> : null}
            </button>
          </li>
        </ul>

        <div className="hf-rail-foot">
          {desktop&&<SettingsButton/>}
          <div className="hf-member" title={name || undefined}>
            <span className="hf-avatar" aria-hidden="true">
              {initial}
            </span>
            <span className="hf-member-name">{name}</span>
          </div>
          <button type="button" className="hf-navbtn hf-signout" onClick={onLogout}>
            <SignoutIcon />
            <span className="hf-navlabel">退出</span>
          </button>
        </div>
      </nav>

      <div className="hf-stage">
        <header className="hf-mast">
          <div className="hf-mast-text">
            <span className="hf-eyebrow"><span className="hf-wordmark">Handoff</span><span className="hf-section-name">{sectionLabel}</span></span>
            {props.picker}
            {solo ? <span className="hf-tag">个人</span> : null}
          </div>
          {section === "board" ? (
            <div className="hf-mast-actions">
              <UserGuide/>
              <button type="button" className="hf-publish" onClick={onPublish}>
                ＋ 发布任务
              </button>
            </div>
          ) : null}
        </header>

        {section==="board" && props.tabs}
        <div className="ws-body">{children}</div>
      </div>
      </NetworkSettings>
    </main>
  );
}
