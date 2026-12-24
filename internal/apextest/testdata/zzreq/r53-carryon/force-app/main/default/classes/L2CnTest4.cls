@IsTest
private class L2CnTest4 {
    @IsTest static void delete_201_200u() { L2Cn.grant(); L2Cn.go('delete', 201, '200=u', false); }
    @IsTest static void delete_2_0g() { L2Cn.grant(); L2Cn.go('delete', 2, '0=g', false); }
    @IsTest static void delete_201_0g() { L2Cn.grant(); L2Cn.go('delete', 201, '0=g', false); }
    @IsTest static void delete_201_200g() { L2Cn.grant(); L2Cn.go('delete', 201, '200=g', false); }
    @IsTest static void delete_201_0e_200a() { L2Cn.grant(); L2Cn.go('delete', 201, '0=e;200=a', false); }
    @IsTest static void delete_201_0t_200e() { L2Cn.grant(); L2Cn.go('delete', 201, '0=t;200=e', false); }
    @IsTest static void delete_201_0e_200t() { L2Cn.grant(); L2Cn.go('delete', 201, '0=e;200=t', false); }
    @IsTest static void delete_401_0a_400e() { L2Cn.grant(); L2Cn.go('delete', 401, '0=a;400=e', false); }
    @IsTest static void delete_2_u_0e() { L2Cn.grant(); L2Cn.go('delete', 2, '0=e', true); }
    @IsTest static void delete_201_u_0e() { L2Cn.grant(); L2Cn.go('delete', 201, '0=e', true); }
    @IsTest static void delete_201_u_200e() { L2Cn.grant(); L2Cn.go('delete', 201, '200=e', true); }
    @IsTest static void delete_2_u_0a() { L2Cn.grant(); L2Cn.go('delete', 2, '0=a', true); }
    @IsTest static void delete_201_u_0a() { L2Cn.grant(); L2Cn.go('delete', 201, '0=a', true); }
    @IsTest static void delete_201_u_200a() { L2Cn.grant(); L2Cn.go('delete', 201, '200=a', true); }
    @IsTest static void delete_2_u_0t() { L2Cn.grant(); L2Cn.go('delete', 2, '0=t', true); }
    @IsTest static void delete_201_u_0t() { L2Cn.grant(); L2Cn.go('delete', 201, '0=t', true); }
    @IsTest static void delete_201_u_200t() { L2Cn.grant(); L2Cn.go('delete', 201, '200=t', true); }
    @IsTest static void delete_2_u_0u() { L2Cn.grant(); L2Cn.go('delete', 2, '0=u', true); }
    @IsTest static void delete_201_u_0u() { L2Cn.grant(); L2Cn.go('delete', 201, '0=u', true); }
    @IsTest static void delete_201_u_200u() { L2Cn.grant(); L2Cn.go('delete', 201, '200=u', true); }
    @IsTest static void delete_2_u_0g() { L2Cn.grant(); L2Cn.go('delete', 2, '0=g', true); }
    @IsTest static void delete_201_u_0g() { L2Cn.grant(); L2Cn.go('delete', 201, '0=g', true); }
    @IsTest static void delete_201_u_200g() { L2Cn.grant(); L2Cn.go('delete', 201, '200=g', true); }
    @IsTest static void delete_201_u_0e_200a() { L2Cn.grant(); L2Cn.go('delete', 201, '0=e;200=a', true); }
    @IsTest static void delete_201_u_0t_200e() { L2Cn.grant(); L2Cn.go('delete', 201, '0=t;200=e', true); }
    @IsTest static void delete_201_u_0e_200t() { L2Cn.grant(); L2Cn.go('delete', 201, '0=e;200=t', true); }
    @IsTest static void delete_401_u_0a_400e() { L2Cn.grant(); L2Cn.go('delete', 401, '0=a;400=e', true); }
    @IsTest static void insert_201_u_0e() { L2Cn.grant(); L2Cn.go('insert', 201, '0=e', true); }
    @IsTest static void insert_201_u_200v() { L2Cn.grant(); L2Cn.go('insert', 201, '200=v', true); }
    @IsTest static void update_201_u_0e() { L2Cn.grant(); L2Cn.go('update', 201, '0=e', true); }
    @IsTest static void update_201_u_200v() { L2Cn.grant(); L2Cn.go('update', 201, '200=v', true); }
}
