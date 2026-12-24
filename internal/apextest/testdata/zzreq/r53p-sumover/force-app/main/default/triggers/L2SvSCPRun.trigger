trigger L2SvSCPRun on L2SvSCP__c (before update, after update) {
    L2Sv.parent('P', Trigger.isBefore, Trigger.old, Trigger.new);
}
