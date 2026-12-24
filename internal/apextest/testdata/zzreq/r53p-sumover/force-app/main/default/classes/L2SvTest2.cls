@IsTest
private class L2SvTest2 {
    @IsTest static void SC_over() { L2Sv.go('SC', false, true, new List<String>{'swap|a,5,x,p0;b,5,x,p0;c,5,y,p0;d,5,x,p1;e,null,x,p0|upd|a,6,,;d,4,,', 'move|a,5,x,p0;b,5,x,p0;c,5,y,p0;d,5,x,p1;e,null,x,p0|upd|a,,,p1', 'off|a,5,x,p0;b,5,x,p0;c,5,y,p0;d,5,x,p1;e,null,x,p0|upd|a,6,,', 'under|a,5,x,p0;b,5,x,p0;c,5,y,p0;d,5,x,p1;e,null,x,p0|upd|a,4,,', 'null|a,5,x,p0;b,5,x,p0;c,5,y,p0;d,5,x,p1;e,null,x,p0|upd|a,null,,', 'all|a,5,x,p0;b,5,x,p0;c,5,y,p0;d,5,x,p1;e,null,x,p0|upd|a,1,,;b,1,,;c,1,,;d,1,,'}); }
    @IsTest static void SC_more() { L2Sv.go('SC', false, true, new List<String>{'ins|a,0,x,p0;b,0,x,p1|ins|r,5,x,p0', 'insBoth|a,0,x,p0;b,0,x,p1|ins|r,5,x,p0;s,5,x,p1', 'net|a,0,x,p0;b,0,x,p1|ins|r,5,x,p0;s,-5,x,p1', 'low|a,0,x,p0;b,0,x,p1|ins|r,-5,x,p0', 'null|a,0,x,p0;b,0,x,p1|ins|r,null,x,p0', 'del|a,0,x,p0;b,0,x,p1|del|a,,,'}); }
    @IsTest static void SC_rows() { L2Sv.go('SC', false, true, new List<String>{'insP||insP|new', 'insPs|a,5,x,p0|insP|new', 'delP|a,5,x,p0|delP|p0', 'delPempty|a,5,x,p0|delP|p1', 'delPzero|a,0,x,p0|delP|p0', 'undP|a,5,x,p0|undP|p0'}); }
    @IsTest static void SC_rowsMore() { L2Sv.go('SC', false, true, new List<String>{'undPempty|a,5,x,p0|undP|p1', 'noteP|a,5,x,p0|noteP|p0', 'movP|a,5,x,p0|movP|p0', 'movPempty|a,5,x,p0|movP|p1', 'movPzero|a,0,x,p0|movP|p0', 'tieP|a,5,x,p0;b,5,x,p1|delP|p0'}); }
}
