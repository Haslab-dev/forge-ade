export const EXPECTED_PROTOCOL_VERSION = 1;

export type Role = 'view_only' | 'full_control';

export type ConnectionState =
  | 'unpaired'
  | 'connecting'
  | 'authenticating'
  | 'connected'
  | 'reconnecting'
  | 'error';

export interface PairingCredentials {
  hostUrl: string;
  token: string;
}

export interface HostInfo {
  protocolVersion: number;
  workspace?: string;
  role: Role;
  deviceId?: string;
  deviceName?: string;
}

export interface FileInfo {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  mode?: string;
  modTime?: string;
  hidden?: boolean;
  gitIgnored?: boolean;
  gitStatus?: string;
  children?: FileInfo[];
}

export interface FileReadResult {
  path: string;
  content: string;
  binary?: boolean;
  size?: number;
}

export interface GitFileStatus {
  path: string;
  dir?: string;
  staging: 'staged' | 'unstaged' | 'untracked' | string;
  status: string;
  additions: number;
  deletions: number;
}

export interface GitStatusResult {
  branch: string;
  staged: GitFileStatus[];
  unstaged: GitFileStatus[];
  untracked: GitFileStatus[];
  conflicts?: GitFileStatus[];
}

export interface DiffHunk {
  oldStart: number;
  oldLines: number;
  newStart: number;
  newLines: number;
  header: string;
  body: string[];
}

export interface BoardTask {
  id: string;
  key: string;
  title: string;
  description?: string;
  status: 'todo' | 'in_progress' | 'in_review' | 'in_testing' | 'done' | string;
  priority: 'low' | 'medium' | 'high' | 'urgent' | string;
  assignee?: string;
  labels?: string[];
  sessionId?: string;
  branch?: string;
  filesTouched?: number;
  createdAt: number;
  updatedAt: number;
}

export interface RemoteDevice {
  id: string;
  name: string;
  role: Role;
  createdAt: string;
  lastUsedAt?: string;
  revoked: boolean;
}

export interface BotSummary {
  id: string;
  name: string;
  role: string;
  systemPrompt?: string;
  limitations?: string;
  agentId?: string;
  agentType?: string;
  model?: string;
  workspacePath?: string;
  homeSessionId?: string;
  avatar?: string;
  paused: boolean;
  createdAt?: number;
  runningTasks: number;
  totalTasks: number;
  lastActivity?: number;
}

export interface BotTaskView {
  sessionId: string;
  botId: string;
  title: string;
  status: string;
  harness?: string;
  currentStep?: string;
  summary?: string;
  stepCount: number;
  createdAt: number;
  updatedAt: number;
}

export interface PetFrameRect {
  x: number;
  y: number;
  w: number;
  h: number;
  row: number;
}

export interface PetOption {
  id: string;
  displayName: string;
}

export interface PetConfig {
  showPet: boolean;
  petId: string;
  displayName: string;
  size: number;
  offsetRight: number;
  offsetBottom: number;
  fps: number;
  hasSprite: boolean;
  frames?: PetFrameRect[];
  availablePets?: PetOption[];
}

export interface PermissionOption {
  optionId: string;
  name?: string;
  kind?: string;
}

export interface PendingApproval {
  id: string;
  kind: 'permission' | 'question';
  sessionId?: string;
  title: string;
  description?: string;
  tool?: string;
  arguments?: Record<string, unknown>;
  options?: PermissionOption[];
  timestamp: number;
}

export interface ChatMessage {
  id: string;
  role: 'user' | 'assistant' | 'system';
  content: string;
  thinking?: string;
  toolCalls?: ToolCallBadge[];
  streaming?: boolean;
  timestamp: number;
  loaded?: boolean;
}

export interface ToolCallBadge {
  id: string;
  name: string;
  status: 'running' | 'done' | 'error';
  detail?: string;
  input?: string;
  output?: string;
}

export interface PtySessionInfo {
  id: string;
  title?: string;
  cwd?: string;
  cols?: number;
  rows?: number;
  alive?: boolean;
}

export interface AgentEvent {
  epoch: string;
  seq: number;
  eventType: string;
  payload: Record<string, unknown>;
}

export interface AgentSessionSummary {
  id: string;
  title: string;
  agentId?: string;
  status?: string;
  cwd?: string;
  model?: string;
  projectName?: string;
  botId?: string;
  botName?: string;
  source?: string;
  updatedAt?: number | string;
}

export interface ModelSummary {
  id: string;
  name: string;
  provider?: string;
  agentId?: string;
  active?: boolean;
}

export interface AgentSummary {
  id: string;
  name: string;
  kind: string;
  available: boolean;
}

export interface ThemeSummary {
  appearance: 'dark' | 'light' | string;
  paletteId: string;
  glassEnabled: boolean;
  glassOpacity: number;
  backgroundKind?: string;
  backgroundPreset?: string;
  backgroundOpacity: number;
  backgroundBlur: number;
  hasBackgroundImage: boolean;
  colors: Record<string, string>;
}
