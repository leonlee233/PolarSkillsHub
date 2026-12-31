#!/usr/bin/env node
/**
 * Read-only, no-model verification through DSH's installed skill registry and
 * local-file provider. Run with the installed Electron executable in node mode:
 *   ELECTRON_RUN_AS_NODE=1 "$DSH_NODE_EXECUTABLE" scripts/probe_dsh_skills.mjs <home>
 *
 * The caller owns a private, disposable <home>. This script does not read
 * profile settings, credentials, transcripts, or arbitrary skills. stdout is
 * a JSON report for a disposable workspace and its private user home.
 */
import { createRequire } from 'node:module'
import { lstat, mkdir, realpath } from 'node:fs/promises'
import path from 'node:path'
import process from 'node:process'

const [home] = process.argv.slice(2)
if (!home || process.argv.length !== 3 || !path.isAbsolute(home) || !process.env.DSH_INSTALL_DIR) {
  throw new Error('usage: probe_dsh_skills.mjs /absolute/disposable/home (within the installed DSH runtime)')
}
if (home.split(path.sep).includes('..')) throw new Error('home must be a disposable absolute directory without .. segments')
const supplied = await lstat(home)
if (supplied.isSymbolicLink()) throw new Error('home must not be a symbolic link')
if (!supplied.isDirectory() || (supplied.mode & 0o077)) throw new Error('home must be a private user directory')
if (process.env.ELECTRON_RUN_AS_NODE !== '1' || !process.versions.electron) {
  throw new Error('run with ELECTRON_RUN_AS_NODE=1 using the installed Electron executable')
}
const anchor = path.join(process.env.DSH_INSTALL_DIR, 'package.json')
const require = createRequire(anchor)
const packageVersion = require('./package.json').version
const skillVersion = require('@deepseek-ai/dsh-skill/package.json').version
const fsVersion = require('@deepseek-ai/dsh-skill-filesystem/package.json').version
if (skillVersion !== packageVersion || fsVersion !== packageVersion) {
  throw new Error(`version mismatch: DSH ${packageVersion}, skill ${skillVersion}, filesystem ${fsVersion}`)
}
const { Context } = await import(require.resolve('@deepseek-ai/cordis'))
const { SkillRegistry } = await import(require.resolve('@deepseek-ai/dsh-skill'))
const { FileSystemSkillProvider } = await import(require.resolve('@deepseek-ai/dsh-skill-filesystem'))
const realHome = await realpath(home)
if (realHome !== home) throw new Error('home changed path while opening; use its canonical absolute path')
const project = path.join(realHome, 'sample-project')
const user = realHome
await mkdir(path.join(project, '.git'), { recursive: true })
await mkdir(path.join(realHome, '.dsh'), { recursive: true })
await mkdir(path.join(realHome, '.agents'), { recursive: true })
const absolute = p => path.resolve(p)
const context = new Context()
const registry = new SkillRegistry(context, { collectCacheMaxEntries: 8 })
const abort = new AbortController()
let provider, dispose
const warnings = []
const logger = context.logger
const previousWarn = logger.warn
logger.warn = function (...args) { warnings.push(args.map(String).join(' ')) }
try {
  try {
    provider = new FileSystemSkillProvider(context, {
      signal: abort.signal, invalidate() {},
    }, {
      providerName: 'psh-smoke-filesystem',
      includeDefaultRoots: true,
      watch: false,
      dshHome: absolute(path.join(realHome, '.dsh')),
      agentsHome: absolute(path.join(realHome, '.agents')),
      customSkillDirs: [],
    })
    dispose = registry.registerProvider(() => provider)
  } catch (error) {
    await provider?.dispose()
    throw error
  }
  const summarize = skill => ({
    name: skill.name, description: skill.description,
    invocation: skill.invocation, source: skill.source, provider: skill.provider,
    path: skill.path, resourceBase: skill.resourceBase,
  })
  const results = []
  for (const cwd of [project, user]) {
    warnings.length = 0
    const snapshot = await registry.snapshot({ cwd })
    if (!snapshot.complete) throw new Error(`incomplete discovery: ${warnings.join('; ')}`)
    const duplicateShadow = warnings.filter(line => line.includes('from user-dsh ignored because a higher-priority skill already exists'))
    if (warnings.length !== duplicateShadow.length) throw new Error(`unexpected discovery warning: ${warnings.join('; ')}`)
    const skills = snapshot.skills.map(summarize)
    const probes = []
    for (const skill of skills) {
      warnings.length = 0
      const definition = await registry.get(skill.name, { cwd })
      if (!definition) throw new Error(`discovered skill could not be loaded: ${skill.name}`)
      if (definition.name !== skill.name || warnings.some(line => !line.includes('from user-dsh ignored because a higher-priority skill already exists'))) {
        throw new Error(`definition mismatch or warnings: ${skill.name}: ${warnings.join('; ')}`)
      }
      probes.push({ name: definition.name, path: definition.path, content: definition.content })
    }
    results.push({
      cwd, complete: snapshot.complete, skills,
      loaded: probes, shadowed: duplicateShadow,
    })
  }
  // Main thread waits for these pure reads only; no profile, model, watcher or network service starts.
  process.stdout.write(JSON.stringify({
    versions: { dsh: packageVersion, skill: skillVersion, filesystem: fsVersion, electron: process.versions.electron },
    roots: { project, user }, results,
  }) + '\n')
} finally {
  abort.abort()
  await provider?.dispose()
  dispose?.()
  logger.warn = previousWarn
}
