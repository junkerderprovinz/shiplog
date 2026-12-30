<?php
/* The engine and the libraries its build carries, as its components command
   prints them, each with its (i) from the locale files. The engine comes
   first, the rest by name, with ParleyPort last so it stays next to GlimStone.
   A row without a version or a repository is left out, and so is an engine too
   old to know the command. */
return function ($cmd, $L) {
  $rows = json_decode((string)@shell_exec($cmd), true);
  $out = array();
  if (!is_array($rows)) return $out;
  foreach ($rows as $c) {
    if (empty($c['name']) || empty($c['version']) || empty($c['repoUrl'])) continue;
    $key = 's_cc_'.strtolower($c['name']);
    $out[] = array('name' => $c['name'], 'version' => $c['version'], 'repo' => $c['repoUrl'],
                   'hint' => isset($L[$key]) ? $L[$key] : '');
  }
  $rank = function ($n) { return $n === 'Engine' ? 0 : ($n === 'ParleyPort' ? 2 : 1); };
  usort($out, function ($a, $b) use ($rank) {
    return ($rank($a['name']) - $rank($b['name'])) ?: strcasecmp($a['name'], $b['name']);
  });
  return $out;
};
