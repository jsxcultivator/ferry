import { describe, expect, it } from 'vitest'
import { normalizePath, pathSegments, parentPath, basename, joinPath, isDescendant, completeSegment, splitForCompletion, crumbPath, collapseCrumbs } from './path'

describe('normalizePath', () => {
  it('ensures a leading slash', () => {
    expect(normalizePath('foo/bar')).toBe('/foo/bar')
  })
  it('resolves .. segments', () => {
    expect(normalizePath('/a/b/../c')).toBe('/a/c')
  })
  it('collapses to root', () => {
    expect(normalizePath('/a/../..')).toBe('/')
    expect(normalizePath('')).toBe('/')
  })
  it('drops redundant slashes and dot segments', () => {
    expect(normalizePath('/a//./b/')).toBe('/a/b')
  })
})

describe('pathSegments / crumbPath / parentPath / basename', () => {
  it('splits into segments', () => {
    expect(pathSegments('/a/b/c')).toEqual(['a', 'b', 'c'])
    expect(pathSegments('/')).toEqual([])
  })
  it('builds crumb paths', () => {
    expect(crumbPath('/a/b/c', 1)).toBe('/a/b')
  })
  it('finds the parent', () => {
    expect(parentPath('/a/b')).toBe('/a')
    expect(parentPath('/a')).toBe('/')
    expect(parentPath('/')).toBe('/')
  })
  it('finds the basename', () => {
    expect(basename('/a/b/c.txt')).toBe('c.txt')
    expect(basename('/')).toBe('/')
  })
})

describe('joinPath', () => {
  it('joins from root', () => {
    expect(joinPath('/', 'foo')).toBe('/foo')
  })
  it('joins nested', () => {
    expect(joinPath('/a/b', 'c')).toBe('/a/b/c')
  })
})

describe('isDescendant', () => {
  it('root is ancestor of everything', () => {
    expect(isDescendant('/', '/a/b')).toBe(true)
  })
  it('matches exact and nested paths', () => {
    expect(isDescendant('/a', '/a')).toBe(true)
    expect(isDescendant('/a', '/a/b')).toBe(true)
    expect(isDescendant('/a', '/ab')).toBe(false)
  })
})

describe('completeSegment', () => {
  it('matches case-insensitive prefixes, sorted', () => {
    expect(completeSegment('sr', ['srv', 'SrvLogs', 'etc'])).toEqual(['srv', 'SrvLogs'])
  })
})

describe('collapseCrumbs', () => {
  it('does not collapse short paths', () => {
    expect(collapseCrumbs('/srv/www/app').collapsed).toBeNull()
  })
  it('folds the middle of long paths, keeping the first and last segments', () => {
    const plan = collapseCrumbs('/srv/www/app/public/assets/images', 2)
    expect(plan.head.map((s) => s.seg)).toEqual(['srv'])
    expect(plan.tail.map((s) => s.seg)).toEqual(['assets', 'images'])
    expect(plan.collapsed?.map((s) => s.seg)).toEqual(['www', 'app', 'public'])
  })
})

describe('splitForCompletion', () => {
  it('splits a trailing partial segment', () => {
    expect(splitForCompletion('/srv/wwwdir')).toEqual({ dir: '/srv', partial: 'wwwdir' })
  })
  it('treats a trailing slash as a complete directory', () => {
    expect(splitForCompletion('/srv/www/')).toEqual({ dir: '/srv/www', partial: '' })
  })
  it('treats an empty string as root', () => {
    expect(splitForCompletion('')).toEqual({ dir: '/', partial: '' })
  })
})
